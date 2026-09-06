package garage

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// The /vehicles/{vehicleID} subtree is shared by three modules, so the server
// composes it from these registrars rather than each module mounting its own
// conflicting subrouter.

// CollectionRoutes mounts the routes on /vehicles itself.
func (h *Handler) CollectionRoutes(r chi.Router) {
	r.Get("/", h.list)
	r.Post("/", h.create)
}

// ItemRoutes mounts the routes on a single vehicle.
func (h *Handler) ItemRoutes(r chi.Router) {
	r.Get("/", h.get)
	r.Patch("/", h.update)
	r.Delete("/", h.remove)
	r.Get("/odometer", h.listReadings)
	r.Post("/odometer", h.addReading)
}

// TopLevelRoutes mounts the routes that are not scoped to a vehicle path.
func (h *Handler) TopLevelRoutes(r chi.Router) {
	r.Delete("/odometer-readings/{readingID}", h.deleteReading)
	r.Get("/vin/{vin}", h.decodeVIN)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	vehicles, err := h.svc.List(r.Context(), httpx.MustAccountID(r.Context()))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, map[string]any{"vehicles": vehicles})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in VehicleInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	vehicle, err := h.svc.Create(r.Context(), httpx.MustAccountID(r.Context()), httpx.Tier(r.Context()), in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusCreated, vehicle)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	vehicle, err := h.svc.Get(r.Context(), httpx.MustAccountID(r.Context()), vehicleID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, vehicle)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var patch VehiclePatch
	if err := httpx.Decode(w, r, &patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	vehicle, err := h.svc.Update(r.Context(), httpx.MustAccountID(r.Context()), vehicleID, patch)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, vehicle)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.Delete(r.Context(), httpx.MustAccountID(r.Context()), vehicleID); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}

func (h *Handler) listReadings(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	readings, err := h.svc.ListReadings(r.Context(), httpx.MustAccountID(r.Context()), vehicleID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, map[string]any{"readings": readings})
}

func (h *Handler) addReading(w http.ResponseWriter, r *http.Request) {
	vehicleID, err := httpx.PathUUID(r, "vehicleID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	var in OdometerInput
	if err := httpx.Decode(w, r, &in); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	reading, err := h.svc.AddReading(r.Context(), httpx.MustAccountID(r.Context()), vehicleID, in)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusCreated, reading)
}

func (h *Handler) deleteReading(w http.ResponseWriter, r *http.Request) {
	readingID, err := httpx.PathUUID(r, "readingID")
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.DeleteReading(r.Context(), httpx.MustAccountID(r.Context()), readingID); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}

func (h *Handler) decodeVIN(w http.ResponseWriter, r *http.Request) {
	result, err := h.svc.DecodeVIN(r.Context(), chi.URLParam(r, "vin"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, result)
}
