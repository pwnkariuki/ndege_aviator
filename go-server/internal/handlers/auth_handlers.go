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
	"golang.org/x/crypto/bcrypt"
)

type registerRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	username := strings.TrimSpace(req.Username)
	if !isValidEmail(email) {
		fail(c, http.StatusBadRequest, "enter a valid email address")
		return
	}
	if len(username) < 3 || !validUsername(username) {
		fail(c, http.StatusBadRequest, "username must be at least 3 characters")
		return
	}
	if req.Phone != "" && !isValidPhone(req.Phone) {
		fail(c, http.StatusBadRequest, "enter a valid phone number")
		return
	}
	if err := validatePassword(req.Password); err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	var exists int
	if err := h.Engine.DB().QueryRow("SELECT 1 FROM users WHERE email = $1 OR username = $2", email, username).Scan(&exists); err == nil {
		fail(c, http.StatusConflict, "an account with that email or username already exists")
		return
	}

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
		email, username, req.Phone, string(hash),
	).Scan(&userID); err != nil {
		fail(c, http.StatusConflict, "an account with that email or username already exists")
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
	_ = expires
	var user models.User
	var phone sql.NullString
	_ = h.Engine.DB().QueryRow(`
		SELECT id, email, username, phone, password_hash, balance, is_admin, created_at, last_login_at
		FROM users WHERE id = $1`, userID).Scan(
		&user.ID, &user.Email, &user.Username, &phone, &user.PasswordHash, &user.Balance,
		&user.IsAdmin, &user.CreatedAt, &user.LastLoginAt,
	)
	if phone.Valid {
		user.Phone = &phone.String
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
	var user models.User
	var phone sql.NullString
	err := h.Engine.DB().QueryRow(`
		SELECT id, email, username, phone, password_hash, balance, is_admin, created_at, last_login_at
		FROM users WHERE email = $1 OR username = $1`, strings.ToLower(req.Identifier)).Scan(
		&user.ID, &user.Email, &user.Username, &phone, &user.PasswordHash, &user.Balance,
		&user.IsAdmin, &user.CreatedAt, &user.LastLoginAt,
	)
	if err != nil {
		var user2 models.User
		if err2 := h.Engine.DB().QueryRow(`
			SELECT id, email, username, phone, password_hash, balance, is_admin, created_at, last_login_at
			FROM users WHERE LOWER(username) = $1`, strings.ToLower(req.Identifier)).Scan(
			&user2.ID, &user2.Email, &user2.Username, &phone, &user2.PasswordHash, &user2.Balance,
			&user2.IsAdmin, &user2.CreatedAt, &user2.LastLoginAt,
		); err2 == nil {
			user = user2
			err = nil
		}
	}
	if err != nil {
		fail(c, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		fail(c, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if _, err := h.Engine.DB().Exec(`UPDATE users SET last_login_at = NOW() WHERE id = $1`, user.ID); err != nil {
		fail(c, http.StatusInternalServerError, "could not update session")
		return
	}
	token, expires, err := auth.GenerateToken(user.ID, user.Username, user.Email, h.Cfg.JWTSecret, h.Cfg.JWTExpiry)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create token")
		return
	}
	_ = expires
	c.JSON(http.StatusOK, gin.H{
		"message": "Welcome back.",
		"token":   token,
		"user":    user.View(),
		"balance": user.Balance,
	})
}

func (h *Handler) Me(c *gin.Context) {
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
	tokenValue, _ := c.Get("token")
	token := tokenValue.(string)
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
