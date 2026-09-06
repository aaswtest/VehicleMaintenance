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
		// Development: unlock straight away so the whole gated path — free-tier
		// limit, purchase, unlocked garage — is exercisable without Stripe keys.
		if err := s.grant(ctx, accountID, "stub", "development-unlock"); err != nil {
			return nil, err
		}
		slog.WarnContext(ctx, "granted lifetime entitlement without payment (stripe not configured)",
			"account_id", accountID)
		return &CheckoutSession{URL: s.webOrigin + "/settings?unlocked=1", Stub: true}, nil
	}

	if s.cfg.StripePriceID == "" {
		return nil, httpx.Internal(fmt.Errorf("GARAGE_STRIPE_PRICE_ID is not set"))
	}

	// Prefilling the address saves a step at checkout and lets Stripe's receipt
	// reach the right person.
	var email string
	if account, err := s.store.GetAccountByID(ctx, accountID); err == nil {
		email = account.Email
	}

	url, err := s.stripe.createCheckoutSession(ctx, accountID.String(), email,
		s.webOrigin+"/settings?unlocked=1",
		s.webOrigin+"/settings?checkout=cancelled",
	)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("create checkout session: %w", err))
	}
	return &CheckoutSession{URL: url}, nil
}

// HandleWebhook authenticates and applies a Stripe event.
//
// It reads the raw body itself rather than taking a decoded struct, because the
// signature is over the exact bytes Stripe sent — re-encoding would invalidate it.
func (s *Service) HandleWebhook(w http.ResponseWriter, r *http.Request) error {
	if !s.cfg.StripeEnabled() || s.cfg.StripeWebhookSecret == "" {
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
	if event.Type != "checkout.session.completed" {
		return nil
	}
	object := event.Data.Object
	if object.PaymentStatus != "paid" {
		return nil
	}

	rawAccountID := object.ClientReferenceID
	if rawAccountID == "" {
		rawAccountID = object.Metadata["account_id"]
	}
	accountID, err := uuid.Parse(rawAccountID)
	if err != nil {
		slog.ErrorContext(r.Context(), "paid checkout session has no usable account id",
			"session_id", object.ID, "event_id", event.ID)
		// Acknowledged: retrying cannot fix a malformed reference, and this needs
		// a human to reconcile rather than an endless redelivery loop.
		return nil
	}

	if err := s.grant(r.Context(), accountID, "stripe", object.ID); err != nil {
		return err
	}
	slog.InfoContext(r.Context(), "unlocked account from stripe checkout",
		"account_id", accountID, "session_id", object.ID)
	return nil
}

// grant is idempotent: replaying the same webhook re-writes the same row.
func (s *Service) grant(ctx context.Context, accountID uuid.UUID, source, externalRef string) error {
	now := time.Now()
	if _, err := s.store.UpsertEntitlement(ctx, sqlcgen.UpsertEntitlementParams{
		AccountID:   accountID,
		Tier:        "lifetime",
		Source:      normalizeSource(source),
		ExternalRef: externalRef,
		UnlockedAt:  &now,
	}); err != nil {
		return httpx.Internal(fmt.Errorf("grant entitlement: %w", err))
	}
	return nil
}

// normalizeSource maps an internal label onto the values the schema allows.
func normalizeSource(source string) string {
	switch source {
	case "stripe":
		return "stripe"
	case "appstore":
		return "appstore"
	default:
		// The development stub is recorded as a manual grant, so a real
		// environment can tell it apart from a genuine purchase.
		return "manual"
	}
}
