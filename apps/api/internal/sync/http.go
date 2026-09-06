package sync

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Get("/sync", h.pull)
}

func (h *Handler) pull(w http.ResponseWriter, r *http.Request) {
	limit := httpx.QueryInt(r, "limit", DefaultLimit, 1, MaxLimit)
	resp, err := h.svc.Pull(r.Context(), httpx.MustAccountID(r.Context()), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, resp)
}
