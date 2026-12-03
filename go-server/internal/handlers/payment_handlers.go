package handlers

import (
	"fmt"
	"net/http"
	"time"

	"ndege/internal/auth"
	"ndege/internal/daraja"
	"ndege/internal/models"

	"github.com/gin-gonic/gin"
)

type mpesaSTKRequest struct {
	Amount float64 `json:"amount"`
	Phone  string  `json:"phone"`
}

func (h *Handler) MpesaSTKPush(c *gin.Context) {
	user := authCurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req mpesaSTKRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	amount, err := parseAmount(req.Amount)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	phone := req.Phone
	if phone == "" && user.Phone != nil {
		phone = *user.Phone
	}
	if phone == "" {
		fail(c, http.StatusBadRequest, "phone number is required")
		return
	}

	cfg := daraja.Config{
		Env:            h.Cfg.DarajaEnv,
		ConsumerKey:    h.Cfg.DarajaConsumerKey,
		ConsumerSecret: h.Cfg.DarajaConsumerSecret,
		Shortcode:      h.Cfg.DarajaShortcode,
		Passkey:        h.Cfg.DarajaPasskey,
		CallbackURL:    h.Cfg.DarajaCallbackURL,
	}
	resp, err := daraja.STKPush(cfg, phone, amount, fmt.Sprintf("NDEGE-%d", user.ID), "Ndege wallet deposit")
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	_, err = h.Engine.DB().Exec(`
		INSERT INTO mpesa_deposits (user_id, checkout_request_id, merchant_request_id, phone, amount, status)
		VALUES ($1, $2, $3, $4, $5, 'pending')
	`, user.ID, resp.CheckoutRequestID, resp.MerchantRequestID, phone, amount)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not record deposit")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message":           "STK push sent. Check your phone to complete payment.",
		"checkoutRequestId": resp.CheckoutRequestID,
		"merchantRequestId": resp.MerchantRequestID,
		"customerMessage":   resp.CustomerMessage,
	})
}

func (h *Handler) MpesaCallback(c *gin.Context) {
	if h.Cfg.DarajaCallbackSecret != "" {
		if c.GetHeader("X-Callback-Secret") != h.Cfg.DarajaCallbackSecret {
			c.JSON(http.StatusUnauthorized, gin.H{"ResultCode": 1, "ResultDesc": "unauthorized"})
			return
		}
	}
	var payload struct {
		Body struct {
			StkCallback struct {
				MerchantRequestID string `json:"MerchantRequestID"`
				CheckoutRequestID string `json:"CheckoutRequestID"`
				ResultCode        int    `json:"ResultCode"`
				ResultDesc        string `json:"ResultDesc"`
				CallbackMetadata  struct {
					Item []struct {
						Name  string      `json:"Name"`
						Value interface{} `json:"Value"`
					} `json:"Item"`
				} `json:"CallbackMetadata"`
			} `json:"stkCallback"`
		} `json:"Body"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ResultCode": 1, "ResultDesc": "invalid payload"})
		return
	}
	cb := payload.Body.StkCallback

	var depositID int64
	var userID int64
	var amount float64
	var status string
	tx, err := h.Engine.DB().Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ResultCode": 1, "ResultDesc": "db error"})
		return
	}
	defer tx.Rollback()
	err = tx.QueryRow(`
		SELECT id, user_id, amount, status FROM mpesa_deposits WHERE checkout_request_id = $1 FOR UPDATE
	`, cb.CheckoutRequestID).Scan(&depositID, &userID, &amount, &status)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "accepted"})
		return
	}
	if status != "pending" {
		c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "already processed"})
		return
	}

	if cb.ResultCode != 0 {
		_, _ = tx.Exec(`
			UPDATE mpesa_deposits SET status = 'failed', result_code = $1, result_desc = $2, updated_at = NOW()
			WHERE id = $3
		`, cb.ResultCode, cb.ResultDesc, depositID)
		_ = tx.Commit()
		c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "accepted"})
		return
	}

	receipt := ""
	for _, item := range cb.CallbackMetadata.Item {
		if item.Name == "MpesaReceiptNumber" {
			if v, ok := item.Value.(string); ok {
				receipt = v
			}
		}
		if item.Name == "Amount" {
			if v, ok := item.Value.(float64); ok {
				amount = v
			}
		}
	}

	var balance float64
	if err := tx.QueryRow(`SELECT balance FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&balance); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ResultCode": 1, "ResultDesc": "user not found"})
		return
	}
	newBalance := balance + amount
	if _, err := tx.Exec(`UPDATE users SET balance = $1 WHERE id = $2`, newBalance, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ResultCode": 1, "ResultDesc": "balance update failed"})
		return
	}
	ref := "MPESA-" + receipt
	if receipt == "" {
		ref = fmt.Sprintf("MPESA-%d", depositID)
	}
	if _, err := tx.Exec(`
		INSERT INTO transactions (user_id, type, amount, balance_after, status, reference, description)
		VALUES ($1, 'deposit', $2, $3, 'completed', $4, 'M-Pesa deposit')
	`, userID, amount, newBalance, ref); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ResultCode": 1, "ResultDesc": "transaction record failed"})
		return
	}
	if _, err := tx.Exec(`
		UPDATE mpesa_deposits SET status = 'completed', mpesa_receipt = $1, result_code = 0, result_desc = $2, processed_at = NOW(), updated_at = NOW()
		WHERE id = $3
	`, receipt, cb.ResultDesc, depositID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ResultCode": 1, "ResultDesc": "deposit update failed"})
		return
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"ResultCode": 1, "ResultDesc": "commit failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "accepted"})
}

func (h *Handler) MpesaStatus(c *gin.Context) {
	user := authCurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	checkoutID := c.Param("checkoutId")
	var status, receipt string
	var amount float64
	err := h.Engine.DB().QueryRow(`
		SELECT status, amount, COALESCE(mpesa_receipt, '') FROM mpesa_deposits
		WHERE checkout_request_id = $1 AND user_id = $2
	`, checkoutID, user.ID).Scan(&status, &amount, &receipt)
	if err != nil {
		fail(c, http.StatusNotFound, "deposit not found")
		return
	}
	// If still pending, optionally query Daraja
	if status == "pending" {
		cfg := daraja.Config{
			Env:            h.Cfg.DarajaEnv,
			ConsumerKey:    h.Cfg.DarajaConsumerKey,
			ConsumerSecret: h.Cfg.DarajaConsumerSecret,
			Shortcode:      h.Cfg.DarajaShortcode,
			Passkey:        h.Cfg.DarajaPasskey,
			CallbackURL:    h.Cfg.DarajaCallbackURL,
		}
		code, desc, r, qerr := daraja.QuerySTK(cfg, checkoutID)
		if qerr == nil {
			if code == 0 {
				status = "completed"
				if r != "" {
					receipt = r
				}
				_, _ = h.Engine.DB().Exec(`UPDATE mpesa_deposits SET status='completed', mpesa_receipt=$1, result_desc=$2, updated_at=NOW() WHERE checkout_request_id=$3`, receipt, desc, checkoutID)
			} else if code != 1032 && code != 1037 {
				// not user cancelled / timeout
				status = "failed"
				_, _ = h.Engine.DB().Exec(`UPDATE mpesa_deposits SET status='failed', result_desc=$1, updated_at=NOW() WHERE checkout_request_id=$2`, desc, checkoutID)
			}
			_ = amount
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"status":     status,
		"amount":     amount,
		"receipt":    receipt,
		"checkoutId": checkoutID,
	})
}

func authCurrentUser(c *gin.Context) *models.User {
	// helper alias to avoid import cycle naming
	return auth.CurrentUser(c)
}

type b2cWithdrawRequest struct {
	Amount float64 `json:"amount"`
	Phone  string  `json:"phone"`
}

func (h *Handler) MpesaB2CWithdraw(c *gin.Context) {
	user := authCurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req b2cWithdrawRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	amount, err := parseAmount(req.Amount)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	phone := req.Phone
	if phone == "" && user.Phone != nil {
		phone = *user.Phone
	}
	if phone == "" {
		fail(c, http.StatusBadRequest, "phone number is required")
		return
	}
	if amount > user.Balance {
		fail(c, http.StatusBadRequest, "insufficient balance")
		return
	}

	cfg := daraja.Config{
		Env:                         h.Cfg.DarajaEnv,
		ConsumerKey:                 h.Cfg.DarajaConsumerKey,
		ConsumerSecret:              h.Cfg.DarajaConsumerSecret,
		Shortcode:                   h.Cfg.DarajaShortcode,
		Passkey:                     h.Cfg.DarajaPasskey,
		CallbackURL:                 h.Cfg.DarajaCallbackURL,
		DarajaB2CShortcode:          h.Cfg.DarajaB2CShortcode,
		DarajaB2CInitiator:          h.Cfg.DarajaB2CInitiator,
		DarajaB2CSecurityCredential: h.Cfg.DarajaB2CSecurityCredential,
	}
	if cfg.DarajaB2CShortcode == "" {
		cfg.DarajaB2CShortcode = cfg.Shortcode
	}
	resultURL := h.Cfg.DarajaB2CResultURL
	if resultURL == "" && h.Cfg.DarajaCallbackURL != "" {
		resultURL = h.Cfg.DarajaCallbackURL + "/b2c/result"
	}
	timeoutURL := h.Cfg.DarajaB2CTimeoutURL
	if timeoutURL == "" && h.Cfg.DarajaCallbackURL != "" {
		timeoutURL = h.Cfg.DarajaCallbackURL + "/b2c/timeout"
	}

	// Deduct balance and record pending withdrawal atomically
	tx, err := h.Engine.DB().Begin()
	if err != nil {
		fail(c, http.StatusInternalServerError, "db error")
		return
	}
	defer tx.Rollback()
	var balance float64
	if err := tx.QueryRow(`SELECT balance FROM users WHERE id = $1 FOR UPDATE`, user.ID).Scan(&balance); err != nil {
		fail(c, http.StatusInternalServerError, "user not found")
		return
	}
	if amount > balance {
		fail(c, http.StatusBadRequest, "insufficient balance")
		return
	}
	newBalance := balance - amount
	if _, err := tx.Exec(`UPDATE users SET balance = $1 WHERE id = $2`, newBalance, user.ID); err != nil {
		fail(c, http.StatusInternalServerError, "balance update failed")
		return
	}
	ref := fmt.Sprintf("WD-%d-%d", user.ID, time.Now().Unix())
	var withdrawalID int64
	if err := tx.QueryRow(`
		INSERT INTO mpesa_withdrawals (user_id, phone, amount, status)
		VALUES ($1, $2, $3, 'pending') RETURNING id
	`, user.ID, phone, amount).Scan(&withdrawalID); err != nil {
		fail(c, http.StatusInternalServerError, "could not record withdrawal")
		return
	}
	if _, err := tx.Exec(`
		INSERT INTO transactions (user_id, type, amount, balance_after, status, reference, description)
		VALUES ($1, 'withdrawal', $2, $3, 'pending', $4, 'M-Pesa withdrawal')
	`, user.ID, amount, newBalance, ref); err != nil {
		fail(c, http.StatusInternalServerError, "transaction record failed")
		return
	}
	if err := tx.Commit(); err != nil {
		fail(c, http.StatusInternalServerError, "commit failed")
		return
	}

	resp, err := daraja.B2C(cfg, phone, amount, "Ndege withdrawal", resultURL, timeoutURL)
	if err != nil {
		// refund
		_, _ = h.Engine.DB().Exec(`UPDATE users SET balance = balance + $1 WHERE id = $2`, amount, user.ID)
		_, _ = h.Engine.DB().Exec(`UPDATE mpesa_withdrawals SET status = 'failed', result_desc = $1, updated_at = NOW() WHERE id = $2`, err.Error(), withdrawalID)
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	_, _ = h.Engine.DB().Exec(`
		UPDATE mpesa_withdrawals SET conversation_id = $1, originator_conversation_id = $2, updated_at = NOW() WHERE id = $3
	`, resp.ConversationID, resp.OriginatorConversationID, withdrawalID)
	c.JSON(http.StatusOK, gin.H{
		"message":        "Withdrawal initiated. Funds will be sent to your M-Pesa.",
		"conversationId": resp.ConversationID,
	})
}

func (h *Handler) MpesaB2CResult(c *gin.Context) {
	var payload struct {
		Result struct {
			ResultType               int    `json:"ResultType"`
			ResultCode               int    `json:"ResultCode"`
			ResultDesc               string `json:"ResultDesc"`
			OriginatorConversationID string `json:"OriginatorConversationID"`
			ConversationID           string `json:"ConversationID"`
			TransactionID            string `json:"TransactionID"`
			ResultParameters         struct {
				ResultParameter []struct {
					Key   string      `json:"Key"`
					Value interface{} `json:"Value"`
				} `json:"ResultParameter"`
			} `json:"ResultParameters"`
		} `json:"Result"`
	}
	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ResultCode": 1, "ResultDesc": "invalid payload"})
		return
	}
	r := payload.Result
	receipt := r.TransactionID
	for _, p := range r.ResultParameters.ResultParameter {
		if p.Key == "TransactionReceipt" {
			if v, ok := p.Value.(string); ok {
				receipt = v
			}
		}
	}
	var withdrawalID int64
	var userID int64
	var amount float64
	var status string
	err := h.Engine.DB().QueryRow(`
		SELECT id, user_id, amount, status FROM mpesa_withdrawals
		WHERE originator_conversation_id = $1 OR conversation_id = $2
	`, r.OriginatorConversationID, r.ConversationID).Scan(&withdrawalID, &userID, &amount, &status)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "accepted"})
		return
	}
	if status != "pending" {
		c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "already processed"})
		return
	}
	if r.ResultCode != 0 {
		// refund
		_, _ = h.Engine.DB().Exec(`UPDATE users SET balance = balance + $1 WHERE id = $2`, amount, userID)
		_, _ = h.Engine.DB().Exec(`UPDATE mpesa_withdrawals SET status = 'failed', result_code = $1, result_desc = $2, updated_at = NOW() WHERE id = $3`, r.ResultCode, r.ResultDesc, withdrawalID)
		c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "accepted"})
		return
	}
	_, _ = h.Engine.DB().Exec(`UPDATE mpesa_withdrawals SET status = 'completed', mpesa_receipt = $1, result_code = 0, result_desc = $2, updated_at = NOW() WHERE id = $3`, receipt, r.ResultDesc, withdrawalID)
	c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "accepted"})
}

func (h *Handler) MpesaB2CTimeout(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"ResultCode": 0, "ResultDesc": "accepted"})
}
