package auth

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ndege/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	jwt.RegisteredClaims
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func parseDuration(value string) time.Duration {
	if len(value) < 2 {
		return 7 * 24 * time.Hour
	}
	unit := value[len(value)-1:]
	amount, err := strconv.Atoi(value[:len(value)-1])
	if err != nil || amount <= 0 {
		return 7 * 24 * time.Hour
	}
	switch unit {
	case "d":
		return time.Duration(amount) * 24 * time.Hour
	case "h":
		return time.Duration(amount) * time.Hour
	case "m":
		return time.Duration(amount) * time.Minute
	case "s":
		return time.Duration(amount) * time.Second
	default:
		return 7 * 24 * time.Hour
	}
}

func GenerateToken(userID int64, username, email, secret, expiry string) (string, time.Time, error) {
	now := time.Now()
	expires := now.Add(parseDuration(expiry))
	claims := Claims{
		Username: username,
		Email:    email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   fmt.Sprintf("%d", userID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	return token, expires, err
}

func ParseToken(token, secret string) (*Claims, error) {
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil || !parsed.Valid {
		return nil, fmt.Errorf("invalid or expired token")
	}
	return claims, nil
}

func IsBlacklisted(db *sql.DB, token string) bool {
	var exists int
	err := db.QueryRow("SELECT 1 FROM sessions_blacklist WHERE token_hash = $1", HashToken(token)).Scan(&exists)
	return err == nil
}

func IsSessionInvalidated(db *sql.DB, claims *Claims) bool {
	var invalidBefore time.Time
	err := db.QueryRow(
		"SELECT session_invalid_before FROM users WHERE id = $1",
		claims.Subject,
	).Scan(&invalidBefore)
	if err != nil || claims.IssuedAt == nil {
		return false
	}
	return !claims.IssuedAt.Time.After(invalidBefore)
}

func Middleware(db *sql.DB, secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := ""
		header := c.GetHeader("Authorization")
		if strings.HasPrefix(header, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		}
		if token == "" {
			if cookie, err := c.Cookie("ndege_token"); err == nil {
				token = cookie
			}
		}
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required. Please log in."})
			c.Abort()
			return
		}
		if IsBlacklisted(db, token) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Session has been ended. Please log in again."})
			c.Abort()
			return
		}
		claims, err := ParseToken(token, secret)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Your session has expired. Please log in again."})
			c.Abort()
			return
		}
		if IsSessionInvalidated(db, claims) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Session has been ended. Please log in again."})
			c.Abort()
			return
		}
		var user models.User
		var phone sql.NullString
		err = db.QueryRow(`
			SELECT id, email, username, phone, password_hash, balance, is_admin, created_at, last_login_at
			FROM users WHERE id = $1`, claims.Subject).
			Scan(&user.ID, &user.Email, &user.Username, &phone, &user.PasswordHash, &user.Balance, &user.IsAdmin, &user.CreatedAt, &user.LastLoginAt)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Account no longer exists."})
			c.Abort()
			return
		}
		if phone.Valid {
			user.Phone = &phone.String
		}
		c.Set("user", &user)
		c.Set("token", token)
		c.Set("userID", user.ID)
		c.Next()
	}
}

func CurrentUser(c *gin.Context) *models.User {
	value, exists := c.Get("user")
	if !exists {
		return nil
	}
	user, ok := value.(*models.User)
	if !ok {
		return nil
	}
	return user
}
