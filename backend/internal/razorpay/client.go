package razorpay

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	KeyID         string
	KeySecret     string
	WebhookSecret string
	HTTP          *http.Client
}

type OrderResponse struct {
	ID       string `json:"id"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
	Receipt  string `json:"receipt"`
	Status   string `json:"status"`
}

func NewClient(keyID, keySecret, webhookSecret string) *Client {
	return &Client{
		KeyID:         keyID,
		KeySecret:     keySecret,
		WebhookSecret: webhookSecret,
		HTTP:          &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Client) IsConfigured() bool {
	if c.KeyID == "" || c.KeySecret == "" {
		return false
	}
	if strings.Contains(c.KeyID, "xxxx") || strings.Contains(c.KeySecret, "xxxx") {
		return false
	}
	return true
}

func (c *Client) CreateOrder(amountPaise int, currency, receipt string) (*OrderResponse, error) {
	if !c.IsConfigured() {
		return nil, fmt.Errorf("Razorpay API keys in backend/.env are still placeholders. Set real rzp_test_... keys from Razorpay Dashboard, or set RAZORPAY_DEMO_MODE=true for local test payments.")
	}

	body, _ := json.Marshal(map[string]any{
		"amount":   amountPaise,
		"currency": currency,
		"receipt":  receipt,
	})
	req, err := http.NewRequest(http.MethodPost, "https://api.razorpay.com/v1/orders", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(c.KeyID, c.KeySecret)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("razorpay create order failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(errBytes)))
	}

	var out OrderResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) VerifyPaymentSignature(orderID, paymentID, signature string) bool {
	if c.KeySecret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(c.KeySecret))
	mac.Write([]byte(orderID + "|" + paymentID))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

func (c *Client) VerifyWebhookSignature(rawBody []byte, signature string) bool {
	if c.WebhookSecret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(c.WebhookSecret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}
