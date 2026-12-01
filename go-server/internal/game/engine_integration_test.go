package game

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	"ndege/internal/config"
	"ndege/internal/database"
	"ndege/internal/ws"
)

func setupTestDB(t *testing.T) *sql.DB {
	cfg := config.Load()
	db, err := database.Connect(cfg)
	if err != nil {
		t.Skipf("database not available: %v", err)
	}
	// Tables already exist in the test database
	return db
}

func TestEngineIntegration_StartAndState(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	hub := &ws.Hub{}
	engine := New(db, hub, config.Load())
	if err := engine.Start(); err != nil {
		t.Fatalf("failed to start engine: %v", err)
	}
	defer engine.Stop()

	state := engine.PublicState()
	if state.Phase == "" {
		t.Error("engine state should have a phase")
	}
}

func TestEngineIntegration_PlaceBetValidation(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	hub := &ws.Hub{}
	engine := New(db, hub, config.Load())
	if err := engine.Start(); err != nil {
		t.Fatalf("failed to start engine: %v", err)
	}
	defer engine.Stop()

	tests := []struct {
		name   string
		amount float64
	}{
		{"too small", 5},
		{"too large", 20000},
		{"zero", 0},
		{"negative", -100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := engine.PlaceBet(1, "test", tt.amount, nil)
			if err == nil {
				t.Errorf("expected error for amount %f", tt.amount)
			}
		})
	}
}

func TestEngineIntegration_AutoCashoutValidation(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	hub := &ws.Hub{}
	engine := New(db, hub, config.Load())
	if err := engine.Start(); err != nil {
		t.Fatalf("failed to start engine: %v", err)
	}
	defer engine.Stop()

	autoCashout := 0.5
	_, err := engine.PlaceBet(1, "test", 100, &autoCashout)
	if err == nil {
		t.Error("expected error for auto cashout < 1.1")
	}

	autoCashout = 50
	_, err = engine.PlaceBet(1, "test", 100, &autoCashout)
	if err == nil {
		t.Error("expected error for auto cashout > 30")
	}
}

func TestEngineIntegration_PlaceBetNotBetting(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	hub := &ws.Hub{}
	engine := New(db, hub, config.Load())
	if err := engine.Start(); err != nil {
		t.Fatalf("failed to start engine: %v", err)
	}
	defer engine.Stop()

	engine.Stop()

	_, err := engine.PlaceBet(1, "test", 100, nil)
	if err == nil {
		t.Error("expected error when engine is stopped")
	}
}

func TestEngineIntegration_DBMethods(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	hub := &ws.Hub{}
	engine := New(db, hub, config.Load())
	if err := engine.Start(); err != nil {
		t.Fatalf("failed to start engine: %v", err)
	}
	defer engine.Stop()

	if engine.DB() == nil {
		t.Error("DB() should return non-nil database")
	}
}

func TestEngineIntegration_GetActiveBet(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	hub := &ws.Hub{}
	engine := New(db, hub, config.Load())
	if err := engine.Start(); err != nil {
		t.Fatalf("failed to start engine: %v", err)
	}
	defer engine.Stop()

	activeBet := engine.GetActiveBet(999999)
	if activeBet != nil {
		t.Error("expected nil active bet for non-existent user")
	}
}

func TestEngineIntegration_CashOut(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	hub := &ws.Hub{}
	engine := New(db, hub, config.Load())
	if err := engine.Start(); err != nil {
		t.Fatalf("failed to start engine: %v", err)
	}
	defer engine.Stop()

	_, _, err := engine.CashOut(1, 1)
	if err == nil {
		t.Error("expected error when no round is flying")
	}
}

func TestEngineIntegration_PlaceBetInsufficientBalance(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()

	hub := &ws.Hub{}
	engine := New(db, hub, config.Load())
	if err := engine.Start(); err != nil {
		t.Fatalf("failed to start engine: %v", err)
	}
	defer engine.Stop()

	var userID int64
	err := db.QueryRow("INSERT INTO users (email, username, password_hash, balance) VALUES ($1, $2, $3, $4) RETURNING id",
		fmt.Sprintf("testuser%d@example.com", time.Now().UnixNano()), "testuser2", "hash", 0.0).Scan(&userID)
	if err != nil {
		t.Fatalf("failed to create test user: %v", err)
	}
	defer db.Exec("DELETE FROM users WHERE id = $1", userID)

	time.Sleep(100 * time.Millisecond)

	_, err = engine.PlaceBet(userID, "testuser2", 100, nil)
	if err == nil {
		t.Error("expected error for insufficient balance")
	}
}
