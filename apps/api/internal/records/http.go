package records

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// VehicleRoutes mounts the collections that hang off a single vehicle. Mounted
// by the server inside the shared /vehicles/{vehicleID} subtree.
func (h *Handler) VehicleRoutes(r chi.Router) {
	r.Get("/maintenance-items", h.listItems)
	r.Post("/maintenance-items", h.createItem)
	r.Get("/service-records", h.listRecords)
	r.Post("/service-records", h.createRecord)
}

// TopLevelRoutes mounts the catalogue and the routes that address an item or a
// record directly.
func (h *Handler) TopLevelRoutes(r chi.Router) {
	r.Get("/service-defs", h.listServiceDefs)

	r.Route("/maintenance-items/{itemID}", func(r chi.Router) {
		r.Patch("/", h.updateItem)
		r.Delete("/", h.deleteItem)
	})

	r.Route("/service-records/{recordID}", func(r chi.Router) {
		r.Get("/", h.getRecord)
		r.Patch("/", h.updateRecord)
		r.Delete("/", h.deleteRecord)
		r.Post("/confirm", h.confirmRecord)
		r.Post("/unconfirm", h.unconfirmRecord)
	})
}

func (h *Handler) listServiceDefs(w http.ResponseWriter, r *http.Request) {
	defs, err := h.svc.ListServiceDefs(r.Context())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, map[string]any{"service_defs": defs})
}

// --- maintenance items ---

func (h *Handler) listItems(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	items, err := h.svc.ListMaintItems(r.Context(), httpx.MustAccountID(r.Context()), vehicleID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, map[string]any{"maintenance_items": items})
}

func (h *Handler) createItem(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in MaintItemInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	item, err := h.svc.CreateMaintItem(r.Context(), httpx.MustAccountID(r.Context()), vehicleID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusCreated, item)
}

func (h *Handler) updateItem(w http.ResponseWriter, r *http.Request) {
	itemID, err := httpx.PathUUID(r, "itemID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var patch MaintItemPatch
	if err := httpx.Decode(w, r, &patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	item, err := h.svc.UpdateMaintItem(r.Context(), httpx.MustAccountID(r.Context()), itemID, patch)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, item)
}

func (h *Handler) deleteItem(w http.ResponseWriter, r *http.Request) {
	itemID, err := httpx.PathUUID(r, "itemID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.DeleteMaintItem(r.Context(), httpx.MustAccountID(r.Context()), itemID); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}

// --- service records ---

func (h *Handler) listRecords(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	recs, err := h.svc.ListServiceRecords(r.Context(), httpx.MustAccountID(r.Context()), vehicleID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, map[string]any{"service_records": recs})
}

func (h *Handler) createRecord(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in ServiceRecordInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	record, err := h.svc.CreateServiceRecord(r.Context(), httpx.MustAccountID(r.Context()), vehicleID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusCreated, record)
}

func (h *Handler) getRecord(w http.ResponseWriter, r *http.Request) {
	recordID, err := httpx.PathUUID(r, "recordID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	record, err := h.svc.GetServiceRecord(r.Context(), httpx.MustAccountID(r.Context()), recordID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, record)
}

func (h *Handler) updateRecord(w http.ResponseWriter, r *http.Request) {
	recordID, err := httpx.PathUUID(r, "recordID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var patch ServiceRecordPatch
	if err := httpx.Decode(w, r, &patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	record, err := h.svc.UpdateServiceRecord(r.Context(), httpx.MustAccountID(r.Context()), recordID, patch)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, record)
}

func (h *Handler) deleteRecord(w http.ResponseWriter, r *http.Request) {
	recordID, err := httpx.PathUUID(r, "recordID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.DeleteServiceRecord(r.Context(), httpx.MustAccountID(r.Context()), recordID); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}

func (h *Handler) confirmRecord(w http.ResponseWriter, r *http.Request) {
	recordID, err := httpx.PathUUID(r, "recordID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	record, err := h.svc.Confirm(r.Context(), httpx.MustAccountID(r.Context()), recordID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, record)
}

func (h *Handler) unconfirmRecord(w http.ResponseWriter, r *http.Request) {
	recordID, err := httpx.PathUUID(r, "recordID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	record, err := h.svc.Unconfirm(r.Context(), httpx.MustAccountID(r.Context()), recordID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, record)
}
