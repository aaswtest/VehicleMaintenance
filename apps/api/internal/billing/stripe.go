package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// stripeClient talks to Stripe over its REST API directly.
//
// The two calls Phase 1 needs — create a Checkout Session, verify a webhook
// signature — are a hundred lines between them, which is not worth the
// dependency surface of the full SDK in a service whose entire billing model is
// one non-consumable product.
type stripeClient struct {
	secretKey     string
	webhookSecret string
	priceID       string
	http          *http.Client
}

func newStripeClient(secretKey, webhookSecret, priceID string) *stripeClient {
	return &stripeClient{
		secretKey:     secretKey,
		webhookSecret: webhookSecret,
		priceID:       priceID,
		http:          &http.Client{Timeout: 15 * time.Second},
	}
}

type stripeSession struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

func (c *stripeClient) createCheckoutSession(ctx context.Context, accountID, email, successURL, cancelURL string) (*stripeSession, error) {
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("line_items[0][price]", c.priceID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("success_url", successURL)
	form.Set("cancel_url", cancelURL)
	// Carried back on the webhook; this is how a payment is matched to an account.
	form.Set("client_reference_id", accountID)
	form.Set("metadata[account_id]", accountID)
	form.Set("metadata[price_id]", c.priceID)
	if email != "" {
		form.Set("customer_email", email)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.stripe.com/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build checkout request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Stripe replays a retried request rather than double-charging.
	req.Header.Set("Idempotency-Key", "checkout-"+accountID+"-"+c.priceID)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call stripe: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read stripe response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("stripe returned %s", resp.Status)
	}

	var session stripeSession
	if err := json.Unmarshal(body, &session); err != nil {
		return nil, fmt.Errorf("decode stripe session: %w", err)
	}
	if session.ID == "" || session.URL == "" {
		return nil, fmt.Errorf("stripe session has no url")
	}
	return &session, nil
}

// webhookEvent is the slice of a Stripe event this service acts on.
type webhookEvent struct {
	Live bool   `json:"livemode"`
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object struct {
			Mode              string            `json:"mode"`
			ID                string            `json:"id"`
			ClientReferenceID string            `json:"client_reference_id"`
			PaymentStatus     string            `json:"payment_status"`
			Metadata          map[string]string `json:"metadata"`
		} `json:"object"`
	} `json:"data"`
}

// webhookTolerance bounds how old a signed payload may be, which is what stops a
// captured webhook from being replayed indefinitely.
const webhookTolerance = 5 * time.Minute

// verifyWebhook authenticates a raw webhook body against the Stripe-Signature
// header and returns the parsed event.
func (c *stripeClient) verifyWebhook(payload []byte, signatureHeader string) (*webhookEvent, error) {
	timestamp, signatures, err := parseSignatureHeader(signatureHeader)
	if err != nil {
		return nil, err
	}

	age := time.Since(time.Unix(timestamp, 0))
	if age > webhookTolerance || age < -webhookTolerance {
		return nil, fmt.Errorf("webhook timestamp is outside the tolerance window")
	}

	mac := hmac.New(sha256.New, []byte(c.webhookSecret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(payload)
	expected := mac.Sum(nil)

	// Stripe sends every currently valid signature during a secret rotation, so
	// any one matching is enough.
	matched := false
	for _, candidate := range signatures {
		decoded, err := hex.DecodeString(candidate)
		if err != nil {
			continue
		}
		if hmac.Equal(decoded, expected) {
			matched = true
			break
		}
	}
	if !matched {
		return nil, fmt.Errorf("webhook signature does not match")
	}

	var event webhookEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, fmt.Errorf("decode webhook payload: %w", err)
	}
	return &event, nil
}

// parseSignatureHeader splits Stripe's "t=...,v1=...,v1=..." header.
func parseSignatureHeader(header string) (timestamp int64, signatures []string, err error) {
	if header == "" {
		return 0, nil, fmt.Errorf("missing Stripe-Signature header")
	}
	for _, part := range strings.Split(header, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(part), "=")
		if !found {
			continue
		}
		switch key {
		case "t":
			timestamp, err = strconv.ParseInt(value, 10, 64)
			if err != nil {
				return 0, nil, fmt.Errorf("malformed webhook timestamp")
			}
		case "v1":
			signatures = append(signatures, value)
		}
	}
	if timestamp == 0 || len(signatures) == 0 {
		return 0, nil, fmt.Errorf("malformed Stripe-Signature header")
	}
	return timestamp, signatures, nil
}
