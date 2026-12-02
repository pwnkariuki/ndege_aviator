package handlers

import (
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"

	"ndege/internal/config"
	"ndege/internal/game"

	"github.com/gin-gonic/gin"
)

var emailRegex = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
var phoneRegex = regexp.MustCompile(`^\+?[0-9\s-]{7,15}$`)
var userRegex = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

type Handler struct {
	Cfg    config.Config
	Engine *game.Engine
}

func New(cfg config.Config, engine *game.Engine) *Handler {
	return &Handler{Cfg: cfg, Engine: engine}
}

func fail(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
}

func dbError(c *gin.Context, err error) {
	if errors.Is(err, game.ErrBalance) || errors.Is(err, game.ErrNotBetting) ||
		errors.Is(err, game.ErrNotFlying) || errors.Is(err, game.ErrBetNotFound) ||
		errors.Is(err, game.ErrAlreadyDone) {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	fail(c, http.StatusInternalServerError, "Something went wrong. Please try again.")
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func isValidEmail(value string) bool { return emailRegex.MatchString(value) }
func isValidPhone(value string) bool { return phoneRegex.MatchString(value) }

func validatePassword(value string) error {
	if len(value) < 8 {
		return errors.New("password must be at least 8 characters long")
	}
	if len(value) > 72 {
		return errors.New("password must be at most 72 characters long")
	}
	hasLetter, hasDigit := false, false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			hasLetter = true
		}
		if r >= '0' && r <= '9' {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return errors.New("password must contain at least one letter and one number")
	}
	return nil
}

func parseAmount(value float64) (float64, error) {
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, errors.New("enter a valid amount greater than zero")
	}
	return round2(value), nil
}

func queryInt(c *gin.Context, key string, fallback, max int) int {
	value := c.Query(key)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 {
		return fallback
	}
	if n > max {
		return max
	}
	return n
}

func validUsername(value string) bool { return len(value) >= 3 && userRegex.MatchString(value) }
