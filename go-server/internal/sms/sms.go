package sms

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type Config struct {
	AccountSID string
	AuthToken  string
	FromNumber string
}

func Send(cfg Config, to, message string) error {
	if cfg.AccountSID == "" || cfg.AuthToken == "" || cfg.FromNumber == "" {
		return fmt.Errorf("sms provider not configured")
	}
	endpoint := "https://api.twilio.com/2010-04-01/Accounts/" + cfg.AccountSID + "/Messages.json"
	data := url.Values{}
	data.Set("To", normalizePhone(to))
	data.Set("From", cfg.FromNumber)
	data.Set("Body", message)
	req, _ := http.NewRequest("POST", endpoint, strings.NewReader(data.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(cfg.AccountSID+":"+cfg.AuthToken)))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("sms send failed: status %d", resp.StatusCode)
	}
	return nil
}

func normalizePhone(phone string) string {
	p := strings.TrimSpace(phone)
	p = strings.TrimPrefix(p, "+")
	p = strings.TrimPrefix(p, "0")
	if strings.HasPrefix(p, "254") {
		return "+" + p
	}
	if len(p) == 9 {
		return "+254" + p
	}
	return "+" + p
}
