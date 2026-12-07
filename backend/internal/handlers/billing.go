package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"time"
)

func (e *Env) CreateRazorpayOrder(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	receipt := "pro_" + uid[:8] + "_" + time.Now().Format("20060102150405")

	if e.Cfg.RazorpayDemoMode {
		demoOrderID := "order_demo_" + uid[:8] + "_" + time.Now().Format("150405")
		_, _ = e.Pool.Exec(r.Context(), `
			INSERT INTO subscriptions (user_id, plan, status, razorpay_order_id, amount_paise, currency)
			VALUES ($1, 'pro', 'pending', $2, $3, 'INR')`,
			uid, demoOrderID, e.Cfg.ProPlanAmountPaise)
		WriteJSON(w, http.StatusOK, map[string]any{
			"order_id":  demoOrderID,
			"amount":    e.Cfg.ProPlanAmountPaise,
			"currency":  "INR",
			"key_id":    "rzp_demo_mode",
			"demo_mode": true,
		})
		return
	}

	order, err := e.Razorpay.CreateOrder(e.Cfg.ProPlanAmountPaise, "INR", receipt)
	if err != nil {
		WriteError(w, http.StatusBadGateway, err.Error())
		return
	}

	_, _ = e.Pool.Exec(r.Context(), `
		INSERT INTO subscriptions (user_id, plan, status, razorpay_order_id, amount_paise, currency)
		VALUES ($1, 'pro', 'pending', $2, $3, 'INR')`,
		uid, order.ID, order.Amount)

	WriteJSON(w, http.StatusOK, map[string]any{
		"order_id":  order.ID,
		"amount":    order.Amount,
		"currency":  order.Currency,
		"key_id":    e.Cfg.RazorpayKeyID,
		"demo_mode": false,
	})
}

func (e *Env) VerifyRazorpayPayment(w http.ResponseWriter, r *http.Request) {
	uid, _ := UserFromContext(r.Context())
	var req struct {
		RazorpayOrderID   string `json:"razorpay_order_id"`
		RazorpayPaymentID string `json:"razorpay_payment_id"`
		RazorpaySignature string `json:"razorpay_signature"`
	}
	if err := DecodeJSON(r, &req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if !(e.Cfg.RazorpayDemoMode && req.RazorpaySignature == "demo_signature") {
		if !e.Razorpay.VerifyPaymentSignature(req.RazorpayOrderID, req.RazorpayPaymentID, req.RazorpaySignature) {
			WriteError(w, http.StatusBadRequest, "invalid razorpay signature")
			return
		}
	}

	validUntil := time.Now().Add(30 * 24 * time.Hour)
	_, err := e.Pool.Exec(r.Context(), `
		UPDATE subscriptions
		SET status = 'active',
		    razorpay_payment_id = $3,
		    razorpay_signature = $4,
		    valid_until = $5,
		    updated_at = NOW()
		WHERE user_id = $1 AND razorpay_order_id = $2`,
		uid, req.RazorpayOrderID, req.RazorpayPaymentID, req.RazorpaySignature, validUntil)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to activate subscription")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"status":      "active",
		"plan":        "pro",
		"valid_until": validUntil,
	})
}

func (e *Env) RazorpayWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "cannot read body")
		return
	}
	sig := r.Header.Get("X-Razorpay-Signature")
	if !e.Razorpay.VerifyWebhookSignature(raw, sig) {
		WriteError(w, http.StatusUnauthorized, "invalid webhook signature")
		return
	}

	var event struct {
		Event   string `json:"event"`
		Payload struct {
			Payment struct {
				Entity struct {
					ID      string `json:"id"`
					OrderID string `json:"order_id"`
				} `json:"entity"`
			} `json:"payment"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &event); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	if event.Event == "payment.captured" {
		validUntil := time.Now().Add(30 * 24 * time.Hour)
		_, _ = e.Pool.Exec(r.Context(), `
			UPDATE subscriptions
			SET status = 'active', razorpay_payment_id = $2, valid_until = $3, updated_at = NOW()
			WHERE razorpay_order_id = $1`,
			event.Payload.Payment.Entity.OrderID, event.Payload.Payment.Entity.ID, validUntil)
	}
	WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
