package handlers

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math/rand"
	"net/http"
	"time"

	"ndege/internal/sms"

	"github.com/gin-gonic/gin"
)

type otpRequest struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

func verifyOTPCode(db *sql.DB, phone, code string) bool {
	hash := sha256.Sum256([]byte(code))
	codeHash := hex.EncodeToString(hash[:])
	var id int64
	var expires time.Time
	var consumed bool
	err := db.QueryRow(`
		SELECT id, expires_at, consumed FROM otp_codes
		WHERE phone = $1 AND code_hash = $2
		ORDER BY created_at DESC LIMIT 1
	`, phone, codeHash).Scan(&id, &expires, &consumed)
	if err != nil || consumed || time.Now().After(expires) {
		return false
	}
	_, err = db.Exec(`UPDATE otp_codes SET consumed = TRUE WHERE id = $1`, id)
	return err == nil
}

func (h *Handler) SendOTP(c *gin.Context) {
	var req otpRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Phone == "" {
		fail(c, http.StatusBadRequest, "phone is required")
		return
	}
	if !isValidPhone(req.Phone) {
		fail(c, http.StatusBadRequest, "invalid phone number")
		return
	}
	// Rate limit: one OTP per 60s per phone
	var recent int
	_ = h.Engine.DB().QueryRow(`
		SELECT COUNT(*) FROM otp_codes WHERE phone = $1 AND created_at > NOW() - INTERVAL '60 seconds'
	`, req.Phone).Scan(&recent)
	if recent > 0 {
		fail(c, http.StatusTooManyRequests, "please wait before requesting another code")
		return
	}

	code := fmt.Sprintf("%06d", rand.Intn(1000000))
	hash := sha256.Sum256([]byte(code))
	codeHash := hex.EncodeToString(hash[:])
	expires := time.Now().Add(5 * time.Minute)
	_, err := h.Engine.DB().Exec(`
		INSERT INTO otp_codes (phone, code_hash, expires_at) VALUES ($1, $2, $3)
	`, req.Phone, codeHash, expires)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create code")
		return
	}

	cfg := sms.Config{
		AccountSID: h.Cfg.TwilioAccountSID,
		AuthToken:  h.Cfg.TwilioAuthToken,
		FromNumber: h.Cfg.TwilioFromNumber,
	}
	if err := sms.Send(cfg, req.Phone, fmt.Sprintf("Your Ndege verification code is %s. It expires in 5 minutes.", code)); err != nil {
		// In sandbox/dev, log code if SMS not configured
		if cfg.AccountSID == "" {
			// allow dev flow
		} else {
			fail(c, http.StatusInternalServerError, "could not send SMS")
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"message": "verification code sent"})
}

func (h *Handler) VerifyOTP(c *gin.Context) {
	var req otpRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Phone == "" || req.Code == "" {
		fail(c, http.StatusBadRequest, "phone and code are required")
		return
	}
	hash := sha256.Sum256([]byte(req.Code))
	codeHash := hex.EncodeToString(hash[:])

	var id int64
	var expires time.Time
	var consumed bool
	err := h.Engine.DB().QueryRow(`
		SELECT id, expires_at, consumed FROM otp_codes
		WHERE phone = $1 AND code_hash = $2
		ORDER BY created_at DESC LIMIT 1
	`, req.Phone, codeHash).Scan(&id, &expires, &consumed)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid code")
		return
	}
	if consumed {
		fail(c, http.StatusBadRequest, "code already used")
		return
	}
	if time.Now().After(expires) {
		fail(c, http.StatusBadRequest, "code expired")
		return
	}
	_, _ = h.Engine.DB().Exec(`UPDATE otp_codes SET consumed = TRUE WHERE id = $1`, id)
	c.JSON(http.StatusOK, gin.H{"message": "phone verified", "verified": true})
}
