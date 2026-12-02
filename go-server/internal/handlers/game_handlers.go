package handlers

import (
	"net/http"
	"strings"

	"ndege/internal/auth"

	"github.com/gin-gonic/gin"
)

func (h *Handler) UserNames(c *gin.Context) {
	names := make([]string, 0)
	rows, err := h.Engine.DB().Query(`SELECT DISTINCT username FROM users WHERE username IS NOT NULL AND username <> '' ORDER BY username LIMIT 20`)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load names")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil && strings.TrimSpace(name) != "" {
			names = append(names, name)
		}
	}
	c.JSON(http.StatusOK, gin.H{"names": names})
}

func (h *Handler) GameState(c *gin.Context) {
	c.JSON(http.StatusOK, h.Engine.PublicState())
}

func (h *Handler) GameHistory(c *gin.Context) {
	rows, err := h.Engine.DB().Query(`
		SELECT id, crash_multiplier, started_at, ended_at, total_bets, total_winnings
		FROM game_rounds WHERE ended_at IS NOT NULL ORDER BY ended_at DESC LIMIT 30`)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load history")
		return
	}
	defer rows.Close()
	history := make([]map[string]interface{}, 0)
	for rows.Next() {
		var id string
		var crash float64
		var startedAt, endedAt interface{}
		var totalBets, totalWinnings float64
		if err := rows.Scan(&id, &crash, &startedAt, &endedAt, &totalBets, &totalWinnings); err != nil {
			fail(c, http.StatusInternalServerError, "could not load history")
			return
		}
		history = append(history, gin.H{
			"id": id, "crash_multiplier": crash, "started_at": startedAt, "ended_at": endedAt,
			"total_bets": totalBets, "total_winnings": totalWinnings,
		})
	}
	if err := rows.Err(); err != nil {
		fail(c, http.StatusInternalServerError, "could not load history")
		return
	}
	c.JSON(http.StatusOK, gin.H{"history": history})
}

func (h *Handler) RecentWinners(c *gin.Context) {
	rows, err := h.Engine.DB().Query(`
		SELECT u.username, b.cashout_multiplier, b.amount, b.settled_at
		FROM bets b JOIN users u ON u.id = b.user_id
		WHERE b.status IN ('cashed_out','won') AND b.cashout_multiplier IS NOT NULL AND b.settled_at IS NOT NULL
		ORDER BY b.settled_at DESC LIMIT 10`)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load recent winners")
		return
	}
	defer rows.Close()
	winners := make([]map[string]interface{}, 0)
	for rows.Next() {
		var username string
		var mult, amount float64
		var settledAt interface{}
		if err := rows.Scan(&username, &mult, &amount, &settledAt); err != nil {
			fail(c, http.StatusInternalServerError, "could not load recent winners")
			return
		}
		winners = append(winners, gin.H{
			"username": username, "multiplier": mult, "payout": round2(amount * mult), "at": settledAt,
		})
	}
	if err := rows.Err(); err != nil {
		fail(c, http.StatusInternalServerError, "could not load recent winners")
		return
	}
	c.JSON(http.StatusOK, gin.H{"winners": winners})
}

func (h *Handler) Leaderboard(c *gin.Context) {
	rows, err := h.Engine.DB().Query(`
		SELECT u.username,
			COUNT(b.id)::int AS bets,
			COALESCE(SUM(CASE WHEN b.status IN ('won','cashed_out') THEN b.amount * b.cashout_multiplier ELSE 0 END), 0) AS winnings
		FROM bets b JOIN users u ON u.id = b.user_id
		WHERE b.status IN ('won','cashed_out')
		GROUP BY u.id, u.username
		ORDER BY winnings DESC
		LIMIT 10`)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load leaderboard")
		return
	}
	defer rows.Close()
	leaderboard := make([]map[string]interface{}, 0)
	for rows.Next() {
		var name string
		var bets int
		var winnings float64
		if err := rows.Scan(&name, &bets, &winnings); err != nil {
			fail(c, http.StatusInternalServerError, "could not load leaderboard")
			return
		}
		leaderboard = append(leaderboard, gin.H{"username": name, "bets": bets, "winnings": winnings})
	}
	if err := rows.Err(); err != nil {
		fail(c, http.StatusInternalServerError, "could not load leaderboard")
		return
	}
	c.JSON(http.StatusOK, gin.H{"leaderboard": leaderboard})
}

func (h *Handler) PlaceBet(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		Amount      float64  `json:"amount"`
		AutoCashout *float64 `json:"autoCashout"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	result, err := h.Engine.PlaceBet(user.ID, user.Username, req.Amount, req.AutoCashout)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	resp := gin.H{"message": "Bet placed."}
	for key, value := range result {
		resp[key] = value
	}
	c.JSON(http.StatusCreated, resp)
}

func (h *Handler) CashOut(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var req struct {
		BetID int64 `json:"betId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid request body")
		return
	}
	payout, multiplier, err := h.Engine.CashOut(user.ID, req.BetID)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Cashed out.", "payout": payout, "multiplier": multiplier})
}

func (h *Handler) ActiveBet(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	bet := h.Engine.GetActiveBet(user.ID)
	returnData := gin.H{"bet": bet}
	c.JSON(http.StatusOK, returnData)
}

func (h *Handler) GameStats(c *gin.Context) {
	user := auth.CurrentUser(c)
	if user == nil {
		fail(c, http.StatusUnauthorized, "authentication required")
		return
	}
	var totalBets int
	var wagered, won float64
	if err := h.Engine.DB().QueryRow(`
		SELECT COUNT(*), COALESCE(SUM(amount),0), COALESCE(SUM(CASE WHEN status IN ('won','cashed_out') THEN amount * cashout_multiplier ELSE 0 END),0)
		FROM bets WHERE user_id = $1`, user.ID).Scan(&totalBets, &wagered, &won); err != nil {
		fail(c, http.StatusInternalServerError, "could not load stats")
		return
	}
	c.JSON(http.StatusOK, gin.H{"bets": totalBets, "wagered": wagered, "won": won, "profit": won - wagered})
}
