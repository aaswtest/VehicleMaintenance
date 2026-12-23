package billing

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/testdb"
	"github.com/google/uuid"
)

func TestCheckoutDisabled(t *testing.T) {
	for _, cfg := range []config.Billing{{}, {Live: true}, {Live: true, DevelopmentStub: true}, {StripeSecretKey: "partial"}} {
		s := NewService(nil, cfg, "")
		session, err := s.StartCheckout(t.Context(), uuid.New())
		var e *httpx.Error
		if session != nil || !errors.As(err, &e) || e.Status != 503 {
			t.Fatalf("unexpected result %v", err)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStripeCheckoutAndReplay(t *testing.T) {
	store := testdb.Open(t)
	ctx := t.Context()
	subject := uuid.NewString()
	acct, err := store.CreateAccount(ctx, sqlcgen.CreateAccountParams{Email: subject + "@example.com", AppleSubject: &subject, DistanceUnit: "mi", Currency: "USD", Locale: "en-US"})
	if err != nil {
		t.Fatal(err)
	}
	account := acct.ID.String()
	if _, err = store.EnsureEntitlement(ctx, acct.ID); err != nil {
		t.Fatal(err)
	}
	cfg := config.Billing{StripeSecretKey: "test", StripePriceID: "price_test", StripeWebhookSecret: uuid.NewString()}
	svc := NewService(store, cfg, "https://example.org")
	id := "cs_" + subject
	svc.stripe.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		for k, v := range map[string]string{"mode": "payment", "line_items[0][price]": cfg.StripePriceID, "line_items[0][quantity]": "1", "metadata[account_id]": account, "metadata[price_id]": cfg.StripePriceID, "client_reference_id": account} {
			if r.Form.Get(k) != v {
				t.Fatalf("bad %s", k)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"id":%q,"url":"https://checkout.stripe.com/test"}`, id)))}, nil
	})
	if _, err := svc.StartCheckout(ctx, acct.ID); err != nil {
		t.Fatal(err)
	}
	send := func(session, ref, price, status, key string, want int) {
		t.Helper()
		var event webhookEvent
		event.Type = "checkout.session.completed"
		obj := &event.Data.Object
		obj.ID = session
		obj.ClientReferenceID = ref
		obj.PaymentStatus = status
		obj.Mode = "payment"
		obj.Metadata = map[string]string{"account_id": ref, "price_id": price}
		body, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		ts := time.Now().Unix()
		mac := hmac.New(sha256.New, []byte(key))
		fmt.Fprintf(mac, "%d.", ts)
		mac.Write(body)
		req := httptest.NewRequest("POST", "/webhooks/stripe", bytes.NewReader(body))
		req.Header.Set("Stripe-Signature", fmt.Sprintf("t=%d,v1=%x", ts, mac.Sum(nil)))
		w := httptest.NewRecorder()
		NewHandler(svc).webhook(w, req)
		if w.Code != want {
			t.Fatalf("status %d want %d", w.Code, want)
		}
	}
	tier := func(want string) sqlcgen.Entitlement {
		t.Helper()
		ent, err := store.GetEntitlement(ctx, acct.ID)
		if err != nil || ent.Tier != want {
			t.Fatalf("tier %s want %s: %v", ent.Tier, want, err)
		}
		return ent
	}
	price, key := cfg.StripePriceID, cfg.StripeWebhookSecret
	send(id, account, price, "paid", "wrong", 400)
	send(id, account, price, "unpaid", key, 200)
	send(id, account, "other", "paid", key, 200)
	send(id, uuid.NewString(), price, "paid", key, 200)
	send("unknown", account, price, "paid", key, 200)
	tier("free")
	send(id, account, price, "paid", key, 200)
	first := tier("lifetime")
	send(id, account, price, "paid", key, 200)
	if second := tier("lifetime"); !first.UpdatedAt.Equal(second.UpdatedAt) || second.ExternalRef != id {
		t.Fatal("payment reapplied")
	}
}
