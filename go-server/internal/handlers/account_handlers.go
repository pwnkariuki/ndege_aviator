package handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ndege/internal/auth"
	"ndege/internal/models"

	"github.com/gin-gonic/gin"
)

func (h *Handler) GetProfile(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user.View(), "balance": user.Balance})
}

func (h *Handler) UpdateProfile(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		Username string `json:"username"`
		Phone    string `json:"phone"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	username := user.Username
	if req.Username != "" {
		if len(req.Username) < 3 || !validUsername(req.Username) {
			fail(c, http.StatusBadRequest, "username must be at least 3 characters using letters, numbers or underscores")
			return
		}
		username = req.Username
	}
	phone := user.Phone
	if req.Phone != "" {
		if !isValidPhone(req.Phone) {
			fail(c, http.StatusBadRequest, "enter a valid phone number")
			return
		}
		phone = &req.Phone
	}
	if _, err := h.Engine.DB().Exec(`UPDATE users SET username = $1, phone = $2 WHERE id = $3`, username, phone, user.ID); err != nil {
		if strings.Contains(err.Error(), "users_username_key") {
			fail(c, http.StatusConflict, "that username is already in use")
			return
		}
		fail(c, http.StatusInternalServerError, "could not update profile")
		return
	}
	var updated models.User
	var updatedPhone sql.NullString
	if err := h.Engine.DB().QueryRow(`
		SELECT id, email, username, phone, password_hash, balance, is_admin, created_at, last_login_at
		FROM users WHERE id = $1`, user.ID).Scan(
		&updated.ID, &updated.Email, &updated.Username, &updatedPhone, &updated.PasswordHash,
		&updated.Balance, &updated.IsAdmin, &updated.CreatedAt, &updated.LastLoginAt,
	); err != nil {
		fail(c, http.StatusInternalServerError, "profile updated but could not reload it")
		return
	}
	if updatedPhone.Valid {
		updated.Phone = &updatedPhone.String
	}
	c.JSON(http.StatusOK, gin.H{"message": "Profile updated.", "user": updated.View()})
}

func (h *Handler) Deposit(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		Amount float64 `json:"amount"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	amount, err := parseAmount(req.Amount)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if amount > 100000 {
		fail(c, http.StatusBadRequest, "single deposit cannot exceed ksh 100000")
		return
	}
	tx, err := h.Engine.DB().Begin()
	if err != nil {
		fail(c, http.StatusInternalServerError, "transaction failed")
		return
	}
	var balance float64
	if err := tx.QueryRow("SELECT balance FROM users WHERE id = $1 FOR UPDATE", user.ID).Scan(&balance); err != nil {
		tx.Rollback()
		fail(c, http.StatusInternalServerError, "could not load balance")
		return
	}
	newBalance := round2(balance + amount)
	if _, err := tx.Exec(`UPDATE users SET balance = $1 WHERE id = $2`, newBalance, user.ID); err != nil {
		tx.Rollback()
		fail(c, http.StatusInternalServerError, "could not update balance")
		return
	}
	reference := "DEP-" + fmt.Sprintf("%x", time.Now().UnixNano()) + strings.ToUpper(fmt.Sprintf("%x", time.Now().Nanosecond()))
	if _, err := tx.Exec(`
		INSERT INTO transactions (user_id, type, amount, balance_after, reference, description)
		VALUES ($1, 'deposit', $2, $3, $4, 'simulated mpesa deposit')`, user.ID, amount, newBalance, reference); err != nil {
		tx.Rollback()
		fail(c, http.StatusInternalServerError, "could not record transaction")
		return
	}
	if err := tx.Commit(); err != nil {
		fail(c, http.StatusInternalServerError, "transaction failed")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Deposit successful.", "balance": newBalance, "reference": reference})
}

func (h *Handler) Withdraw(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		Amount float64 `json:"amount"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	amount, err := parseAmount(req.Amount)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	tx, err := h.Engine.DB().Begin()
	if err != nil {
		fail(c, http.StatusInternalServerError, "transaction failed")
		return
	}
	var balance float64
	if err := tx.QueryRow("SELECT balance FROM users WHERE id = $1 FOR UPDATE", user.ID).Scan(&balance); err != nil {
		tx.Rollback()
		fail(c, http.StatusInternalServerError, "could not load balance")
		return
	}
	if balance < amount {
		tx.Rollback()
		fail(c, http.StatusBadRequest, "insufficient balance")
		return
	}
	newBalance := round2(balance - amount)
	if _, err := tx.Exec(`UPDATE users SET balance = $1 WHERE id = $2`, newBalance, user.ID); err != nil {
		tx.Rollback()
		fail(c, http.StatusInternalServerError, "could not update balance")
		return
	}
	reference := "WD-" + fmt.Sprintf("%x", time.Now().UnixNano()) + strings.ToUpper(fmt.Sprintf("%x", time.Now().Nanosecond()))
	if _, err := tx.Exec(`
		INSERT INTO transactions (user_id, type, amount, balance_after, reference, description)
		VALUES ($1, 'withdrawal', $2, $3, $4, 'withdrawal to mpesa')`, user.ID, amount, newBalance, reference); err != nil {
		tx.Rollback()
		fail(c, http.StatusInternalServerError, "could not record transaction")
		return
	}
	if err := tx.Commit(); err != nil {
		fail(c, http.StatusInternalServerError, "transaction failed")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"message": "Withdrawal successful.", "balance": newBalance, "reference": reference})
}

func (h *Handler) Transactions(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	limit := queryInt(c, "limit", 20, 100)
	offset := queryInt(c, "offset", 0, 10000)
	rows, err := h.Engine.DB().Query(`
		SELECT id, type, amount, balance_after, status, reference, description, created_at
		FROM transactions WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`,
		user.ID, limit, offset)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load transactions")
		return
	}
	defer rows.Close()
	transactions := make([]map[string]interface{}, 0)
	for rows.Next() {
		var id int64
		var typ, status, reference, description string
		var amount, balanceAfter float64
		var createdAt time.Time
		if err := rows.Scan(&id, &typ, &amount, &balanceAfter, &status, &reference, &description, &createdAt); err != nil {
			fail(c, http.StatusInternalServerError, "could not load transactions")
			return
		}
		transactions = append(transactions, gin.H{
			"id": id, "type": typ, "amount": amount, "balance_after": balanceAfter,
			"status": status, "reference": reference, "description": description, "created_at": createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		fail(c, http.StatusInternalServerError, "could not load transactions")
		return
	}
	c.JSON(http.StatusOK, gin.H{"transactions": transactions, "limit": limit, "offset": offset})
}

func (h *Handler) Bets(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	limit := queryInt(c, "limit", 20, 100)
	offset := queryInt(c, "offset", 0, 10000)
	rows, err := h.Engine.DB().Query(`
		SELECT b.id, b.round_id, b.amount, b.auto_cashout, b.cashout_multiplier, b.status,
			b.placed_at, b.settled_at, r.crash_multiplier
		FROM bets b LEFT JOIN game_rounds r ON r.id = b.round_id
		WHERE b.user_id = $1 ORDER BY b.placed_at DESC LIMIT $2 OFFSET $3`,
		user.ID, limit, offset)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load bets")
		return
	}
	defer rows.Close()
	bets := make([]map[string]interface{}, 0)
	for rows.Next() {
		var id int64
		var roundID, status string
		var amount, autoCashout, cashoutMultiplier, crashMultiplier float64
		var autoNull, cashoutNull, crashNull sql.NullFloat64
		var placedAt, settledAt time.Time
		if err := rows.Scan(&id, &roundID, &amount, &autoNull, &cashoutNull, &status, &placedAt, &settledAt, &crashNull); err != nil {
			fail(c, http.StatusInternalServerError, "could not load bets")
			return
		}
		autoCashout = autoNull.Float64
		cashoutMultiplier = cashoutNull.Float64
		crashMultiplier = crashNull.Float64
		bets = append(bets, gin.H{
			"id": id, "round_id": roundID, "amount": amount, "auto_cashout": autoCashout,
			"cashout_multiplier": cashoutMultiplier, "status": status, "placed_at": placedAt, "settled_at": settledAt,
			"crash_multiplier": crashMultiplier,
		})
	}
	if err := rows.Err(); err != nil {
		fail(c, http.StatusInternalServerError, "could not load bets")
		return
	}
	c.JSON(http.StatusOK, gin.H{"bets": bets, "limit": limit, "offset": offset})
}

func (h *Handler) Stats(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var totalBets int
	var wagered, won float64
	var wageredSum, wonSum sql.NullFloat64
	if err := h.Engine.DB().QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(amount),0), COALESCE(SUM(CASE WHEN status IN ('won','cashed_out') THEN amount * cashout_multiplier ELSE 0 END),0)
		FROM bets WHERE user_id = $1`, user.ID).Scan(&totalBets, &wageredSum, &wonSum); err != nil {
		fail(c, http.StatusInternalServerError, "could not load stats")
		return
	}
	wagered = wageredSum.Float64
	won = wonSum.Float64
	c.JSON(http.StatusOK, gin.H{
		"totalBets": totalBets, "wins": 0, "totalWagered": wagered, "totalWon": won, "winRate": 0,
	})
}

func (h *Handler) LogoutAll(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	if _, err := h.Engine.DB().Exec(
		`UPDATE users SET session_invalid_before = NOW() WHERE id = $1`,
		user.ID,
	); err != nil {
		fail(c, http.StatusInternalServerError, "could not logout")
		return
	}
	if _, err := h.Engine.DB().Exec(`DELETE FROM sessions_blacklist WHERE expires_at < NOW()`); err != nil {
		fail(c, http.StatusInternalServerError, "could not clean expired sessions")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "All sessions ended."})
}
