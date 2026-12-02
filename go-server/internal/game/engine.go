package game

import (
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"ndege/internal/config"
	"ndege/internal/ws"
)

const tickInterval = 80 * time.Millisecond

var (
	ErrNotBetting   = errors.New("betting is closed for this round. Wait for the next round")
	ErrNotFlying    = errors.New("the plane is not flying. Cash out during the flight")
	ErrBetNotFound  = errors.New("active bet not found")
	ErrAlreadyDone  = errors.New("this bet has already been cashed out")
	ErrBalance      = errors.New("insufficient balance to place this bet")
)

type Bet struct {
	ID                int64
	UserID            int64
	Username          string
	Amount            float64
	AutoCashout       *float64
	Status            string
	CashoutMultiplier *float64
}

type Round struct {
	ID            string
	CrashPoint    float64
	Phase         string
	BettingEndsAt int64
	StartedAt     int64
	Multiplier    float64
	Bets          map[int64]*Bet
}

type HistoryItem struct {
	ID         string  `json:"id"`
	Multiplier float64 `json:"multiplier"`
	EndedAt    string  `json:"endedAt"`
}

type State struct {
	Phase         string        `json:"phase"`
	RoundID       string        `json:"roundId"`
	Multiplier    float64       `json:"multiplier"`
	CrashPoint    *float64      `json:"crashPoint"`
	BettingEndsAt int64         `json:"bettingEndsAt"`
	StartedAt     int64         `json:"startedAt"`
	History       []HistoryItem `json:"history"`
	Bettors       int           `json:"bettors"`
	ServerNow     int64         `json:"serverNow"`
}

type ActiveBet struct {
	BetID       int64    `json:"betId"`
	Amount      float64  `json:"amount"`
	AutoCashout *float64 `json:"autoCashout"`
}

type queuedBet struct {
	userID      int64
	username    string
	amount      float64
	autoCashout *float64
}

type Engine struct {
	mu           sync.Mutex
	db           *sql.DB
	hub          *ws.Hub
	cfg          config.Config
	round        *Round
	history      []HistoryItem
	queuedBets   map[int64]queuedBet
	bettingTimer *time.Timer
	ticker       *time.Ticker
	tickStop     chan struct{}
	running      bool
}

func New(db *sql.DB, hub *ws.Hub, cfg config.Config) *Engine {
	return &Engine{db: db, hub: hub, cfg: cfg, history: []HistoryItem{}, queuedBets: make(map[int64]queuedBet)}
}

func (e *Engine) DB() *sql.DB {
	return e.db
}

func (e *Engine) Start() error {
	if err := e.loadHistory(); err != nil {
		return err
	}
	e.mu.Lock()
	e.running = true
	e.mu.Unlock()
	e.newRound()
	return nil
}

func (e *Engine) Stop() {
	e.mu.Lock()
	e.running = false
	if e.bettingTimer != nil {
		e.bettingTimer.Stop()
	}
	if e.ticker != nil {
		e.ticker.Stop()
	}
	if e.tickStop != nil {
		close(e.tickStop)
		e.tickStop = nil
	}
	e.mu.Unlock()
}

func (e *Engine) loadHistory() error {
	rows, err := e.db.Query(`
		SELECT id, crash_multiplier, ended_at FROM game_rounds
		WHERE ended_at IS NOT NULL ORDER BY ended_at DESC LIMIT 12`)
	if err != nil {
		return err
	}
	defer rows.Close()
	history := []HistoryItem{}
	for rows.Next() {
		var id string
		var crash float64
		var ended time.Time
		if err := rows.Scan(&id, &crash, &ended); err != nil {
			return err
		}
		history = append(history, HistoryItem{ID: id, Multiplier: round2(crash), EndedAt: ended.Format(time.RFC3339)})
	}
	e.history = history
	return rows.Err()
}

func (e *Engine) PublicState() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	state := State{Phase: "waiting", History: append([]HistoryItem{}, e.history...), ServerNow: time.Now().UnixMilli()}
	if e.round == nil {
		return state
	}
	state.RoundID = e.round.ID
	state.Multiplier = e.round.Multiplier
	state.BettingEndsAt = e.round.BettingEndsAt
	state.StartedAt = e.round.StartedAt
	state.Bettors = len(e.round.Bets)
	state.Phase = e.round.Phase
	if e.round.Phase == "crashed" {
		crash := e.round.CrashPoint
		state.CrashPoint = &crash
	}
	return state
}

func (e *Engine) newRound() {
	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return
	}
	e.stopTickerLocked()
	id := RoundID()
	crashPoint := GenerateCrashPoint()
	endsAt := time.Now().UnixMilli() + int64(e.cfg.BettingMS)
	e.round = &Round{
		ID:            id,
		CrashPoint:    crashPoint,
		Phase:         "betting",
		BettingEndsAt: endsAt,
		Multiplier:    1,
		Bets:          make(map[int64]*Bet),
	}
	e.mu.Unlock()

	if _, err := e.db.Exec(`
		INSERT INTO game_rounds (id, crash_multiplier) VALUES ($1, $2)
		ON CONFLICT (id) DO NOTHING`, id, crashPoint); err != nil {
		fmt.Printf("[game] failed to persist round: %v\n", err)
	}

	e.hub.Broadcast("round:betting", map[string]any{
		"roundId":       id,
		"bettingEndsAt": endsAt,
		"durationMs":    e.cfg.BettingMS,
		"history":       e.PublicState().History,
	})

	e.mu.Lock()
	queued := e.queuedBets
	e.queuedBets = make(map[int64]queuedBet)
	e.bettingTimer = time.AfterFunc(time.Duration(e.cfg.BettingMS)*time.Millisecond, e.launch)
	e.mu.Unlock()

	go func() {
		for _, qb := range queued {
			if _, err := e.PlaceBet(qb.userID, qb.username, qb.amount, qb.autoCashout); err != nil {
				fmt.Printf("[game] queued bet failed: %v\n", err)
			}
		}
	}()
}

func (e *Engine) stopTickerLocked() {
	if e.ticker != nil {
		e.ticker.Stop()
		e.ticker = nil
	}
	if e.tickStop != nil {
		close(e.tickStop)
		e.tickStop = nil
	}
}

func (e *Engine) launch() {
	e.mu.Lock()
	if !e.running || e.round == nil || e.round.Phase != "betting" {
		e.mu.Unlock()
		return
	}
	round := e.round
	round.Phase = "flying"
	round.StartedAt = time.Now().UnixMilli()
	round.Multiplier = 1
	e.mu.Unlock()

	e.hub.Broadcast("round:flying", map[string]any{"roundId": round.ID, "startedAt": round.StartedAt})

	ticker := time.NewTicker(tickInterval)
	stop := make(chan struct{})
	e.mu.Lock()
	e.ticker = ticker
	e.tickStop = stop
	e.mu.Unlock()

	go func() {
		for {
			select {
			case <-ticker.C:
				e.tick(round)
			case <-stop:
				return
			}
		}
	}()
}

func (e *Engine) tick(round *Round) {
	now := time.Now().UnixMilli()
	e.mu.Lock()
	if !e.running || e.round != round || round.Phase != "flying" {
		e.mu.Unlock()
		return
	}
	multiplier := multiplierAt(now - round.StartedAt)
	round.Multiplier = multiplier

	var autoBets []*Bet
	for _, bet := range round.Bets {
		if bet.Status == "pending" && bet.AutoCashout != nil && multiplier >= *bet.AutoCashout {
			autoBets = append(autoBets, bet)
		}
	}
	crashed := multiplier >= round.CrashPoint
	e.mu.Unlock()

	e.hub.Broadcast("round:tick", map[string]any{"roundId": round.ID, "multiplier": multiplier, "at": now})

	for _, bet := range autoBets {
		if _, _, err := e.cashOut(round.ID, bet.UserID, bet.ID, multiplier, true); err != nil {
			fmt.Printf("[game] auto cash-out failed: %v\n", err)
		}
	}
	if crashed {
		e.crash(round)
	}
}

func (e *Engine) crash(round *Round) {
	e.mu.Lock()
	if e.round != round || round.Phase != "flying" {
		e.mu.Unlock()
		return
	}
	round.Phase = "crashed"
	round.Multiplier = round.CrashPoint

	lostIDs := []int64{}
	totalBets := 0.0
	for _, bet := range round.Bets {
		totalBets += bet.Amount
		if bet.Status == "pending" {
			bet.Status = "lost"
			lostIDs = append(lostIDs, bet.ID)
		}
	}
	item := HistoryItem{
		ID:         round.ID,
		Multiplier: round.CrashPoint,
		EndedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	e.history = append([]HistoryItem{item}, e.history...)
	if len(e.history) > 12 {
		e.history = e.history[:12]
	}
	e.stopTickerLocked()
	e.mu.Unlock()

	e.hub.Broadcast("round:crashed", map[string]any{
		"roundId":        round.ID,
		"crashMultiplier": round.CrashPoint,
		"history":        e.PublicState().History,
	})

	go func() {
		if err := e.closeRoundInDB(round.ID, round2(totalBets), lostIDs); err != nil {
			fmt.Printf("[game] failed to close round: %v\n", err)
		}
	}()

	e.mu.Lock()
	e.bettingTimer = time.AfterFunc(time.Duration(e.cfg.RestartMS)*time.Millisecond, e.newRound)
	e.mu.Unlock()
}

func (e *Engine) PlaceBet(userID int64, username string, amount float64, autoCashout *float64) (map[string]any, error) {
	amount = round2(amount)
	if amount < 10 || amount > 10000 {
		return nil, errors.New("bet amount must be between KSh 10 and KSh 10000")
	}
	if autoCashout != nil && (*autoCashout < 1.1 || *autoCashout > 30) {
		return nil, errors.New("auto cash-out must be between 1.10x and 30x")
	}

	e.mu.Lock()
	if !e.running {
		e.mu.Unlock()
		return nil, errors.New("game is not running")
	}
	// Allow queueing a bet for the next round when betting is closed.
	if e.round == nil || e.round.Phase != "betting" {
		// Check balance up front so we don't queue impossible bets.
		var balance float64
		if err := e.db.QueryRow("SELECT balance FROM users WHERE id = $1", userID).Scan(&balance); err != nil {
			e.mu.Unlock()
			return nil, err
		}
		if balance < amount {
			e.mu.Unlock()
			return nil, ErrBalance
		}
		e.queuedBets[userID] = queuedBet{userID: userID, username: username, amount: amount, autoCashout: autoCashout}
		e.mu.Unlock()
		return map[string]any{"queued": true, "amount": amount}, nil
	}
	round := e.round
	e.mu.Unlock()

	betID, balance, err := e.placeBetInDB(userID, amount, autoCashout, round.ID)
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	if e.round != round || round.Phase != "betting" {
		e.mu.Unlock()
		_ = e.refundBetInDB(userID, amount, betID)
		return nil, ErrNotBetting
	}
	bet := &Bet{
		ID:          betID,
		UserID:      userID,
		Username:    username,
		Amount:      amount,
		AutoCashout: autoCashout,
		Status:      "pending",
	}
	round.Bets[betID] = bet
	e.mu.Unlock()

	e.hub.Broadcast("round:betplaced", map[string]any{
		"username": username, "amount": amount, "betId": betID,
		"autoCashout": autoCashout, "mine": false,
	})
	e.hub.SendToUser(userID, "game:betaccepted", map[string]any{
		"betId": betID, "roundId": round.ID, "amount": amount, "balance": balance,
	})

	return map[string]any{"betId": betID, "roundId": round.ID, "amount": amount, "balance": balance}, nil
}

func (e *Engine) CashOut(userID, betID int64) (float64, float64, error) {
	e.mu.Lock()
	if e.round == nil || e.round.Phase != "flying" {
		e.mu.Unlock()
		return 0, 0, ErrNotFlying
	}
	round := e.round
	bet := round.Bets[betID]
	if bet == nil || bet.UserID != userID {
		e.mu.Unlock()
		return 0, 0, ErrBetNotFound
	}
	if bet.Status != "pending" {
		e.mu.Unlock()
		return 0, 0, ErrAlreadyDone
	}
	multiplier := round.Multiplier
	e.mu.Unlock()

	return e.cashOut(round.ID, userID, betID, multiplier, false)
}

func (e *Engine) cashOut(roundID string, userID, betID int64, multiplier float64, automatic bool) (float64, float64, error) {
	e.mu.Lock()
	round := e.round
	if round == nil || round.ID != roundID || round.Phase != "flying" {
		e.mu.Unlock()
		return 0, 0, ErrNotFlying
	}
	bet := round.Bets[betID]
	if bet == nil || bet.UserID != userID {
		e.mu.Unlock()
		return 0, 0, ErrBetNotFound
	}
	if bet.Status != "pending" {
		e.mu.Unlock()
		return 0, 0, ErrAlreadyDone
	}
	bet.Status = "cashed_out"
	bet.CashoutMultiplier = &multiplier
	amount := bet.Amount
	username := bet.Username
	e.mu.Unlock()

	payout := round2(amount * multiplier)
	balance, err := e.applyWinInDB(userID, payout, betID, multiplier, roundID)
	if err != nil {
		e.mu.Lock()
		if current := e.round; current != nil && current.ID == roundID {
			if restored := current.Bets[betID]; restored != nil {
				restored.Status = "pending"
				restored.CashoutMultiplier = nil
			}
		}
		e.mu.Unlock()
		return 0, 0, err
	}

	e.hub.SendToUser(userID, "game:cashedout", map[string]any{
		"betId": betID, "roundId": roundID, "multiplier": multiplier,
		"payout": payout, "balance": balance, "automatic": automatic,
	})
	e.hub.Broadcast("round:cashout", map[string]any{
		"username": username, "multiplier": multiplier, "payout": payout, "automatic": automatic,
	})
	return payout, multiplier, nil
}

func (e *Engine) GetActiveBet(userID int64) *ActiveBet {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.round == nil || e.round.Phase != "flying" {
		return nil
	}
	for _, bet := range e.round.Bets {
		if bet.UserID == userID && bet.Status == "pending" {
			return &ActiveBet{BetID: bet.ID, Amount: bet.Amount, AutoCashout: bet.AutoCashout}
		}
	}
	return nil
}

func (e *Engine) placeBetInDB(userID int64, amount float64, auto *float64, roundID string) (int64, float64, error) {
	tx, err := e.db.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var balance float64
	if err := tx.QueryRow("SELECT balance FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&balance); err != nil {
		return 0, 0, err
	}
	if balance < amount {
		return 0, 0, ErrBalance
	}
	newBalance := round2(balance - amount)
	if _, err := tx.Exec("UPDATE users SET balance = $1 WHERE id = $2", newBalance, userID); err != nil {
		return 0, 0, err
	}

	var betID int64
	if err := tx.QueryRow(`
		INSERT INTO bets (user_id, round_id, amount, auto_cashout, status)
		VALUES ($1, $2, $3, $4, 'pending') RETURNING id`, userID, roundID, amount, auto).Scan(&betID); err != nil {
		return 0, 0, err
	}
	if _, err := tx.Exec(`
		INSERT INTO transactions (user_id, type, amount, balance_after, reference, description)
		VALUES ($1, 'bet', $2, $3, $4, 'Aviator bet')`, userID, amount, newBalance, Reference("BET")); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return betID, newBalance, nil
}

func (e *Engine) applyWinInDB(userID int64, payout float64, betID int64, multiplier float64, roundID string) (float64, error) {
	tx, err := e.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var balance float64
	if err := tx.QueryRow("SELECT balance FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&balance); err != nil {
		return 0, err
	}
	newBalance := round2(balance + payout)
	if _, err := tx.Exec("UPDATE users SET balance = $1 WHERE id = $2", newBalance, userID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`
		UPDATE bets SET status = 'cashed_out', cashout_multiplier = $2, settled_at = NOW() WHERE id = $1`,
		betID, multiplier); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`
		INSERT INTO transactions (user_id, type, amount, balance_after, reference, description)
		VALUES ($1, 'win', $2, $3, $4, $5)`,
		userID, payout, newBalance, Reference("WIN"), fmt.Sprintf("Aviator cash out at %.2fx", multiplier)); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`
		UPDATE game_rounds SET total_winnings = total_winnings + $2 WHERE id = $1`, roundID, payout); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return newBalance, nil
}

func (e *Engine) closeRoundInDB(roundID string, totalBets float64, lostIDs []int64) error {
	tx, err := e.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
		UPDATE game_rounds SET ended_at = NOW(), total_bets = $2 WHERE id = $1`, roundID, totalBets); err != nil {
		return err
	}
	for _, id := range lostIDs {
		if _, err := tx.Exec(`
			UPDATE bets SET status = 'lost', settled_at = NOW() WHERE id = $1 AND status = 'pending'`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (e *Engine) refundBetInDB(userID int64, amount float64, betID int64) error {
	tx, err := e.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var balance float64
	if err := tx.QueryRow("SELECT balance FROM users WHERE id = $1 FOR UPDATE", userID).Scan(&balance); err != nil {
		return err
	}
	newBalance := round2(balance + amount)
	if _, err := tx.Exec("UPDATE users SET balance = $1 WHERE id = $2", newBalance, userID); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE bets SET status = 'refunded', settled_at = NOW() WHERE id = $1", betID); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO transactions (user_id, type, amount, balance_after, reference, description)
		VALUES ($1, 'refund', $2, $3, $4, 'Aviator bet refund')`, userID, amount, newBalance, Reference("RFD")); err != nil {
		return err
	}
	return tx.Commit()
}
