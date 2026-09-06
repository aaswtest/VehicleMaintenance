package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// PrivateRoutes mounts the endpoints an authenticated account uses.
func (h *Handler) PrivateRoutes(r chi.Router) {
	r.Get("/billing/entitlement", h.entitlement)
	r.Post("/billing/checkout", h.checkout)
}

// PublicRoutes mounts the Stripe webhook, which authenticates itself by
// signature rather than by an access token.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Post("/webhooks/stripe", h.webhook)
}

func (h *Handler) entitlement(w http.ResponseWriter, r *http.Request) {
	ent, err := h.svc.Get(r.Context(), httpx.MustAccountID(r.Context()))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, ent)
}

func (h *Handler) checkout(w http.ResponseWriter, r *http.Request) {
	session, err := h.svc.StartCheckout(r.Context(), httpx.MustAccountID(r.Context()))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, session)
}

func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.HandleWebhook(w, r); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	// Stripe only needs a 2xx; anything else schedules a redelivery.
	httpx.Respond(w, http.StatusOK, map[string]string{"received": "ok"})
}
