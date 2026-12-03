package daraja

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Config struct {
	Env                         string
	ConsumerKey                 string
	ConsumerSecret              string
	Shortcode                   string
	Passkey                     string
	CallbackURL                 string
	DarajaB2CShortcode          string
	DarajaB2CInitiator          string
	DarajaB2CSecurityCredential string
}

func BaseURL(env string) string {
	if env == "production" {
		return "https://api.safaricom.co.ke"
	}
	return "https://sandbox.safaricom.co.ke"
}

func AccessToken(cfg Config) (string, error) {
	url := BaseURL(cfg.Env) + "/oauth/v1/generate?grant_type=client_credentials"
	req, _ := http.NewRequest("GET", url, nil)
	req.SetBasicAuth(cfg.ConsumerKey, cfg.ConsumerSecret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   string `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("daraja auth failed: %s", string(b))
	}
	return out.AccessToken, nil
}

func normalizePhone(phone string) string {
	p := strings.TrimSpace(phone)
	p = strings.TrimPrefix(p, "+")
	p = strings.TrimPrefix(p, "0")
	if strings.HasPrefix(p, "254") {
		return p
	}
	if len(p) == 9 {
		return "254" + p
	}
	return p
}

func password(cfg Config, timestamp string) string {
	raw := cfg.Shortcode + cfg.Passkey + timestamp
	return base64.StdEncoding.EncodeToString([]byte(raw))
}

type STKResponse struct {
	MerchantRequestID   string `json:"MerchantRequestID"`
	CheckoutRequestID   string `json:"CheckoutRequestID"`
	ResponseCode        string `json:"ResponseCode"`
	ResponseDescription string `json:"ResponseDescription"`
	CustomerMessage     string `json:"CustomerMessage"`
}

func STKPush(cfg Config, phone string, amount float64, accountRef, desc string) (*STKResponse, error) {
	token, err := AccessToken(cfg)
	if err != nil {
		return nil, err
	}
	timestamp := time.Now().Format("20060102150405")
	body := map[string]any{
		"BusinessShortCode": cfg.Shortcode,
		"Password":          password(cfg, timestamp),
		"Timestamp":         timestamp,
		"TransactionType":   "CustomerPayBillOnline",
		"Amount":            int(amount),
		"PartyA":            normalizePhone(phone),
		"PartyB":            cfg.Shortcode,
		"PhoneNumber":       normalizePhone(phone),
		"CallBackURL":       cfg.CallbackURL,
		"AccountReference":  accountRef,
		"TransactionDesc":   desc,
	}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", BaseURL(cfg.Env)+"/mpesa/stkpush/v1/processrequest", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out STKResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		rb, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("stk push decode: %v %s", err, string(rb))
	}
	if out.ResponseCode != "0" {
		return &out, fmt.Errorf("stk push failed: %s", out.ResponseDescription)
	}
	return &out, nil
}

func QuerySTK(cfg Config, checkoutRequestID string) (int, string, string, error) {
	token, err := AccessToken(cfg)
	if err != nil {
		return -1, "", "", err
	}
	timestamp := time.Now().Format("20060102150405")
	body := map[string]any{
		"BusinessShortCode": cfg.Shortcode,
		"Password":          password(cfg, timestamp),
		"Timestamp":         timestamp,
		"CheckoutRequestID": checkoutRequestID,
	}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", BaseURL(cfg.Env)+"/mpesa/stkpushquery/v1/query", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return -1, "", "", err
	}
	defer resp.Body.Close()
	var out struct {
		ResultCode         int    `json:"ResultCode"`
		ResultDesc         string `json:"ResultDesc"`
		MpesaReceiptNumber string `json:"MpesaReceiptNumber"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return -1, "", "", err
	}
	return out.ResultCode, out.ResultDesc, out.MpesaReceiptNumber, nil
}

type B2CResponse struct {
	ConversationID           string `json:"ConversationID"`
	OriginatorConversationID string `json:"OriginatorConversationID"`
	ResponseCode             string `json:"ResponseCode"`
	ResponseDescription      string `json:"ResponseDescription"`
}

func B2C(cfg Config, phone string, amount float64, remarks, resultURL, timeoutURL string) (*B2CResponse, error) {
	token, err := AccessToken(cfg)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"InitiatorName":      cfg.DarajaB2CInitiator,
		"SecurityCredential": cfg.DarajaB2CSecurityCredential,
		"CommandID":          "BusinessPayment",
		"Amount":             int(amount),
		"PartyA":             cfg.DarajaB2CShortcode,
		"PartyB":             normalizePhone(phone),
		"Remarks":            remarks,
		"QueueTimeOutURL":    timeoutURL,
		"ResultURL":          resultURL,
		"Occasion":           "Withdrawal",
	}
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", BaseURL(cfg.Env)+"/mpesa/b2c/v1/paymentrequest", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out B2CResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		rb, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("b2c decode: %v %s", err, string(rb))
	}
	if out.ResponseCode != "0" {
		return &out, fmt.Errorf("b2c failed: %s", out.ResponseDescription)
	}
	return &out, nil
}
