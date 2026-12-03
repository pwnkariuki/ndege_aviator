package jobs

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"ndege/internal/config"
	"ndege/internal/daraja"
)

func RunReconciler(db *sql.DB, cfg config.Config, interval time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		reconcilePendingDeposits(db, cfg)
	}
}

func reconcilePendingDeposits(db *sql.DB, cfg config.Config) {
	rows, err := db.Query(`
		SELECT id, user_id, checkout_request_id, amount
		FROM mpesa_deposits
		WHERE status = 'pending' AND created_at < NOW() - INTERVAL '2 minutes'
	`)
	if err != nil {
		log.Printf("reconcile query error: %v", err)
		return
	}
	defer rows.Close()
	type dep struct {
		id       int64
		userID   int64
		checkout string
		amount   float64
	}
	var pending []dep
	for rows.Next() {
		var d dep
		if err := rows.Scan(&d.id, &d.userID, &d.checkout, &d.amount); err == nil {
			pending = append(pending, d)
		}
	}
	dCfg := daraja.Config{
		Env:            cfg.DarajaEnv,
		ConsumerKey:    cfg.DarajaConsumerKey,
		ConsumerSecret: cfg.DarajaConsumerSecret,
		Shortcode:      cfg.DarajaShortcode,
		Passkey:        cfg.DarajaPasskey,
		CallbackURL:    cfg.DarajaCallbackURL,
	}
	for _, d := range pending {
		code, desc, receipt, err := daraja.QuerySTK(dCfg, d.checkout)
		if err != nil {
			log.Printf("reconcile query stk error: %v", err)
			continue
		}
		if code == 0 {
			// credit
			tx, err := db.Begin()
			if err != nil {
				continue
			}
			var status string
			err = tx.QueryRow(`SELECT status FROM mpesa_deposits WHERE id = $1 FOR UPDATE`, d.id).Scan(&status)
			if err != nil || status != "pending" {
				tx.Rollback()
				continue
			}
			var balance float64
			if err := tx.QueryRow(`SELECT balance FROM users WHERE id = $1 FOR UPDATE`, d.userID).Scan(&balance); err != nil {
				tx.Rollback()
				continue
			}
			newBalance := balance + d.amount
			if _, err := tx.Exec(`UPDATE users SET balance = $1 WHERE id = $2`, newBalance, d.userID); err != nil {
				tx.Rollback()
				continue
			}
			ref := "MPESA-" + receipt
			if receipt == "" {
				ref = fmt.Sprintf("MPESA-%d", d.id)
			}
			if _, err := tx.Exec(`INSERT INTO transactions (user_id, type, amount, balance_after, status, reference, description) VALUES ($1,'deposit',$2,$3,'completed',$4,'M-Pesa deposit (reconciled)')`, d.userID, d.amount, newBalance, ref); err != nil {
				tx.Rollback()
				continue
			}
			if _, err := tx.Exec(`UPDATE mpesa_deposits SET status='completed', mpesa_receipt=$1, result_desc=$2, processed_at=NOW(), updated_at=NOW() WHERE id=$3`, receipt, desc, d.id); err != nil {
				tx.Rollback()
				continue
			}
			if err := tx.Commit(); err != nil {
				log.Printf("reconcile commit error: %v", err)
			}
		} else if code != 1032 && code != 1037 {
			_, _ = db.Exec(`UPDATE mpesa_deposits SET status='failed', result_desc=$1, updated_at=NOW() WHERE id=$2`, desc, d.id)
		}
	}
}
