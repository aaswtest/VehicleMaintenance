// Package billing owns the one-time unlock and the entitlement it grants.
//
// Phase 1 sells on the web through Stripe because the web ships first (§12).
// Phase 4 adds a StoreKit product; both write the same entitlement row, which is
// why tier and source are separate columns.
package billing

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Service struct {
	store     *db.Store
	stripe    *stripeClient
	cfg       config.Billing
	webOrigin string
}

func NewService(store *db.Store, cfg config.Billing, webOrigin string) *Service {
	return &Service{
		store:     store,
		stripe:    newStripeClient(cfg.StripeSecretKey, cfg.StripeWebhookSecret, cfg.StripePriceID),
		cfg:       cfg,
		webOrigin: webOrigin,
	}
}

type Entitlement struct {
	Tier             string     `json:"tier"`
	Source           string     `json:"source"`
	UnlockedAt       *time.Time `json:"unlocked_at"`
	VehicleLimit     *int       `json:"vehicle_limit"`
	VehiclesUsed     int64      `json:"vehicles_used"`
	DevelopmentStub  bool       `json:"development_stub"`
	StripeConfigured bool       `json:"stripe_configured"`
}

func (s *Service) Get(ctx context.Context, accountID uuid.UUID) (*Entitlement, error) {
	row, err := s.store.EnsureEntitlement(ctx, accountID)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("load entitlement: %w", err))
	}
	used, err := s.store.CountVehicles(ctx, accountID)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("count vehicles: %w", err))
	}

	out := &Entitlement{
		Tier:             row.Tier,
		Source:           row.Source,
		UnlockedAt:       row.UnlockedAt,
		VehiclesUsed:     used,
		DevelopmentStub:  s.cfg.DevelopmentStub,
		StripeConfigured: s.cfg.StripeEnabled(),
	}
	// A paid account has no cap; nil reads better than a sentinel number.
	if row.Tier == "free" {
		limit := s.cfg.FreeTierVehicles
		out.VehicleLimit = &limit
	}
	return out, nil
}

type CheckoutSession struct {
	URL string `json:"url"`
	// True when no Stripe key is configured and the unlock was applied directly.
	// The web app shows a "development unlock" notice rather than a receipt.
	Stub bool `json:"stub"`
}

func (s *Service) StartCheckout(ctx context.Context, accountID uuid.UUID) (*CheckoutSession, error) {
	if !s.cfg.StripeEnabled() {
		if !s.cfg.DevelopmentStub || s.cfg.Live {
			return nil, &httpx.Error{Status: 503, Code: "checkout_disabled", Message: "Checkout is unavailable."}
		}
		// Development: unlock straight away so the whole gated path — free-tier
		// limit, purchase, unlocked garage — is exercisable without Stripe keys.
		if err := s.grantDevelopmentUnlock(ctx, accountID); err != nil {
			return nil, err
		}
		slog.WarnContext(ctx, "granted lifetime entitlement without payment (stripe not configured)",
			"account_id", accountID)
		return &CheckoutSession{URL: s.webOrigin + "/settings?unlocked=1", Stub: true}, nil
	}

	account, err := s.store.GetAccountByID(ctx, accountID)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("load checkout account: %w", err))
	}
	session, err := s.stripe.createCheckoutSession(ctx, accountID.String(), account.Email,
		s.webOrigin+"/settings?unlocked=1",
		s.webOrigin+"/settings?checkout=cancelled",
	)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("create checkout session: %w", err))
	}
	if err := s.store.RecordCheckout(ctx, sqlcgen.RecordCheckoutParams{ID: session.ID, AccountID: accountID, PriceID: s.cfg.StripePriceID}); err != nil {
		return nil, httpx.Internal(err)
	}
	return &CheckoutSession{URL: session.URL}, nil
}

// HandleWebhook authenticates and applies a Stripe event.
//
// It reads the raw body itself rather than taking a decoded struct, because the
// signature is over the exact bytes Stripe sent — re-encoding would invalidate it.
func (s *Service) HandleWebhook(w http.ResponseWriter, r *http.Request) error {
	if !s.cfg.StripeEnabled() {
		return &httpx.Error{
			Status:  http.StatusNotImplemented,
			Code:    "stripe_not_configured",
			Message: "Stripe webhooks are not configured on this server.",
		}
	}

	payload, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return httpx.BadRequest("unreadable_body", "Could not read the webhook body.")
	}

	event, err := s.stripe.verifyWebhook(payload, r.Header.Get("Stripe-Signature"))
	if err != nil {
		slog.WarnContext(r.Context(), "rejected stripe webhook", "error", err)
		return httpx.BadRequest("invalid_signature", "That webhook could not be verified.")
	}

	// Anything else is acknowledged and ignored: returning non-2xx would make
	// Stripe retry an event this service will never act on.
	if event.Type != "checkout.session.completed" && event.Type != "checkout.session.async_payment_succeeded" {
		return nil
	}
	obj := event.Data.Object
	if obj.PaymentStatus != "paid" || obj.Mode != "payment" || event.Live != s.cfg.Live || obj.ID == "" || obj.Metadata["price_id"] != s.cfg.StripePriceID || obj.ClientReferenceID != obj.Metadata["account_id"] {
		return nil
	}
	accountID, err := uuid.Parse(obj.ClientReferenceID)
	if err != nil {
		return nil
	}
	count, err := s.store.FulfillCheckout(r.Context(), sqlcgen.FulfillCheckoutParams{ID: obj.ID, AccountID: accountID, PriceID: s.cfg.StripePriceID})
	if err != nil {
		return httpx.Internal(err)
	}
	if count > 0 {
		slog.InfoContext(r.Context(), "fulfilled checkout", "account_id", accountID)
	}
	return nil
}

func (s *Service) grantDevelopmentUnlock(ctx context.Context, accountID uuid.UUID) error {
	now := time.Now()
	if _, err := s.store.UpsertEntitlement(ctx, sqlcgen.UpsertEntitlementParams{
		AccountID:   accountID,
		Tier:        "lifetime",
		Source:      "manual",
		ExternalRef: "development-unlock",
		UnlockedAt:  &now,
	}); err != nil {
		return httpx.Internal(fmt.Errorf("grant entitlement: %w", err))
	}
	return nil
}
