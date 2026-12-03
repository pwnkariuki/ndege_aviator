package handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"ndege/internal/auth"
	"ndege/internal/models"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

type registerRequest struct {
	Phone    string `json:"phone"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Otp      string `json:"otp"`
}

type loginAttemptState struct {
	failures    int
	lockedUntil time.Time
}

var (
	loginMu       sync.Mutex
	loginAttempts = make(map[string]*loginAttemptState)
)

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	phone := strings.TrimSpace(req.Phone)
	name := strings.TrimSpace(req.Name)
	if !isValidPhone(phone) || len(phone) > 20 {
		fail(c, http.StatusBadRequest, "enter a valid phone number")
		return
	}
	if len(name) < 2 || len(name) > 50 {
		fail(c, http.StatusBadRequest, "name must be 2-50 characters")
		return
	}
	if req.Otp == "" {
		fail(c, http.StatusBadRequest, "verification code is required")
		return
	}
	if !verifyOTPCode(h.Engine.DB(), phone, req.Otp) {
		fail(c, http.StatusBadRequest, "invalid or expired verification code")
		return
	}
	if err := validatePassword(req.Password); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	var exists int
	if err := h.Engine.DB().QueryRow("SELECT 1 FROM users WHERE phone = $1", phone).Scan(&exists); err == nil {
		fail(c, http.StatusConflict, "an account with that phone number already exists")
		return
	}

	email := phone + "@ndege.local"
	username := name
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create account")
		return
	}
	tx, err := h.Engine.DB().Begin()
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create account")
		return
	}
	defer tx.Rollback()
	var userID int64
	if err := tx.QueryRow(
		"INSERT INTO users (email, username, phone, password_hash, balance) VALUES ($1,$2,$3,$4,0) RETURNING id",
		email, username, phone, string(hash),
	).Scan(&userID); err != nil {
		fail(c, http.StatusConflict, "an account with that phone number already exists")
		return
	}
	if _, err := tx.Exec(`UPDATE users SET balance = 500 WHERE id = $1`, userID); err != nil {
		fail(c, http.StatusInternalServerError, "could not credit bonus")
		return
	}
	if _, err := tx.Exec(`
		INSERT INTO transactions (user_id, type, amount, balance_after, reference, description)
		VALUES ($1, 'bonus', 500, 500, $2, 'welcome bonus')`,
		userID, "BONUS-"+fmt.Sprintf("%x", time.Now().UnixNano())); err != nil {
		fail(c, http.StatusInternalServerError, "could not record bonus")
		return
	}
	if err := tx.Commit(); err != nil {
		fail(c, http.StatusInternalServerError, "could not create account")
		return
	}
	token, expires, err := auth.GenerateToken(userID, username, email, h.Cfg.JWTSecret, h.Cfg.JWTExpiry)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create token")
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("ndege_token", token, int(time.Until(expires).Seconds()), "/", "", h.Cfg.CookieSecure, true)
	var user models.User
	var phoneNull sql.NullString
	_ = h.Engine.DB().QueryRow(`
		SELECT id, email, username, phone, password_hash, balance, is_admin, created_at, last_login_at
		FROM users WHERE id = $1`, userID).Scan(
		&user.ID, &user.Email, &user.Username, &phoneNull, &user.PasswordHash, &user.Balance,
		&user.IsAdmin, &user.CreatedAt, &user.LastLoginAt,
	)
	if phoneNull.Valid {
		user.Phone = &phoneNull.String
	}
	c.JSON(http.StatusCreated, gin.H{
		"message": "Account created. Welcome bonus of KSh 500 credited.",
		"token":   token,
		"user":    user.View(),
		"balance": user.Balance,
	})
}

func (h *Handler) Login(c *gin.Context) {
	var req struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Identifier == "" || req.Password == "" {
		fail(c, http.StatusBadRequest, "email/username and password are required")
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Identifier))
	loginMu.Lock()
	if st, ok := loginAttempts[key]; ok && time.Now().Before(st.lockedUntil) {
		loginMu.Unlock()
		fail(c, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}
	loginMu.Unlock()

	var user models.User
	var phone sql.NullString
	err := h.Engine.DB().QueryRow(`
		SELECT id, email, username, phone, password_hash, balance, is_admin, created_at, last_login_at
		FROM users WHERE phone = $1 OR LOWER(username) = LOWER($1) OR LOWER(email) = LOWER($1)`, req.Identifier).Scan(
		&user.ID, &user.Email, &user.Username, &phone, &user.PasswordHash, &user.Balance,
		&user.IsAdmin, &user.CreatedAt, &user.LastLoginAt,
	)
	if err != nil {
		recordLoginFailure(key)
		fail(c, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		recordLoginFailure(key)
		fail(c, http.StatusUnauthorized, "invalid credentials")
		return
	}
	loginMu.Lock()
	delete(loginAttempts, key)
	loginMu.Unlock()
	if _, err := h.Engine.DB().Exec(`UPDATE users SET last_login_at = NOW() WHERE id = $1`, user.ID); err != nil {
		fail(c, http.StatusInternalServerError, "could not update session")
		return
	}
	token, expires, err := auth.GenerateToken(user.ID, user.Username, user.Email, h.Cfg.JWTSecret, h.Cfg.JWTExpiry)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create token")
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("ndege_token", token, int(time.Until(expires).Seconds()), "/", "", h.Cfg.CookieSecure, true)
	c.JSON(http.StatusOK, gin.H{
		"message": "Welcome back.",
		"token":   token,
		"user":    user.View(),
		"balance": user.Balance,
	})
}

func (h *Handler) Me(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var balance float64
	if err := h.Engine.DB().QueryRow("SELECT balance FROM users WHERE id = $1", user.ID).Scan(&balance); err != nil {
		fail(c, http.StatusInternalServerError, "could not load balance")
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user.View(), "balance": balance})
}

func (h *Handler) Logout(c *gin.Context) {
	token := ""
	if header := c.GetHeader("Authorization"); strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if token == "" {
		if cookie, err := c.Cookie("ndege_token"); err == nil {
			token = cookie
		}
	}
	if token != "" {
		var expires time.Time
		if claims, err := auth.ParseToken(token, h.Cfg.JWTSecret); err == nil {
			expires = claims.ExpiresAt.Time
		} else {
			expires = time.Now().Add(time.Hour)
		}
		if _, err := h.Engine.DB().Exec(`
			INSERT INTO sessions_blacklist (token_hash, expires_at) VALUES ($1, $2)
			ON CONFLICT (token_hash) DO NOTHING`, auth.HashToken(token), expires); err != nil {
			fail(c, http.StatusInternalServerError, "could not logout")
			return
		}
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("ndege_token", "", -1, "/", "", h.Cfg.CookieSecure, true)
	c.JSON(http.StatusOK, gin.H{"message": "logged out successfully"})
}

func (h *Handler) ChangePassword(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.CurrentPassword == "" || req.NewPassword == "" {
		fail(c, http.StatusBadRequest, "both passwords are required")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)) != nil {
		fail(c, http.StatusBadRequest, "current password is incorrect")
		return
	}
	if err := validatePassword(req.NewPassword); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not update password")
		return
	}
	if _, err := h.Engine.DB().Exec(`UPDATE users SET password_hash = $1 WHERE id = $2`, string(hash), user.ID); err != nil {
		fail(c, http.StatusInternalServerError, "could not update password")
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "password changed successfully"})
}

func recordLoginFailure(key string) {
	loginMu.Lock()
	defer loginMu.Unlock()
	st := loginAttempts[key]
	if st == nil {
		st = &loginAttemptState{}
		loginAttempts[key] = st
	}
	st.failures++
	if st.failures >= 5 {
		st.lockedUntil = time.Now().Add(15 * time.Minute)
		st.failures = 0
	}
}
