package attachments

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// VehicleRoutes mounts inside the shared /vehicles/{vehicleID} subtree.
func (h *Handler) VehicleRoutes(r chi.Router) {
	r.Get("/attachments", h.listForVehicle)
	r.Put("/photo", h.setPhoto)
}

func (h *Handler) TopLevelRoutes(r chi.Router) {
	r.Post("/attachments", h.create)
	r.Route("/attachments/{attachmentID}", func(r chi.Router) {
		r.Get("/", h.get)
		r.Post("/uploaded", h.markUploaded)
		r.Delete("/", h.remove)
	})
	r.Get("/service-records/{recordID}/attachments", h.listForRecord)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	ticket, err := h.svc.CreateUpload(r.Context(), httpx.MustAccountID(r.Context()), in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusCreated, ticket)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	attachmentID, err := httpx.PathUUID(r, "attachmentID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	item, err := h.svc.Get(r.Context(), httpx.MustAccountID(r.Context()), attachmentID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, item)
}

func (h *Handler) markUploaded(w http.ResponseWriter, r *http.Request) {
	attachmentID, err := httpx.PathUUID(r, "attachmentID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	item, err := h.svc.MarkUploaded(r.Context(), httpx.MustAccountID(r.Context()), attachmentID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, item)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	attachmentID, err := httpx.PathUUID(r, "attachmentID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.Delete(r.Context(), httpx.MustAccountID(r.Context()), attachmentID); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}

func (h *Handler) listForVehicle(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	items, err := h.svc.ListForVehicle(r.Context(), httpx.MustAccountID(r.Context()), vehicleID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, map[string]any{"attachments": items})
}

func (h *Handler) listForRecord(w http.ResponseWriter, r *http.Request) {
	recordID, err := httpx.PathUUID(r, "recordID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	items, err := h.svc.ListForServiceRecord(r.Context(), httpx.MustAccountID(r.Context()), recordID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, map[string]any{"attachments": items})
}

type setPhotoRequest struct {
	AttachmentID *uuid.UUID `json:"attachment_id"`
}

func (h *Handler) setPhoto(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var req setPhotoRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	// A null attachment_id clears the photo.
	if err := h.svc.SetVehiclePhoto(r.Context(), httpx.MustAccountID(r.Context()), vehicleID, req.AttachmentID); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}
