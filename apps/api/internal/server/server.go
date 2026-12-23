// Package server wires the modules into one HTTP surface.
//
// The route tree lives here rather than inside each module because
// /vehicles/{vehicleID} is shared by garage, records and attachments: one place
// that shows the whole URL space is worth more than three modules each mounting
// a fragment of it (§04).
package server

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/attachments"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/billing"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/garage"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/identity"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/records"
	syncmod "github.com/alanmorrison/garage-logbook/apps/api/internal/sync"
)

// New builds the router with every module mounted.
func New(ctx context.Context, cfg config.Config, store *db.Store) (http.Handler, error) {
	objects, err := attachments.NewObjectStore(ctx, cfg.S3)
	if err != nil {
		return nil, err
	}

	identitySvc := identity.NewService(store, cfg.Auth)
	garageSvc := garage.NewService(store, garage.NewVINDecoder(cfg.VPICBase), cfg.Billing)
	recordsSvc := records.NewService(store)
	attachmentsSvc := attachments.NewService(store, objects)
	billingSvc := billing.NewService(store, cfg.Billing, cfg.WebOrigin)
	syncSvc := syncmod.NewService(store)

	identityH := identity.NewHandler(identitySvc)
	garageH := garage.NewHandler(garageSvc)
	recordsH := records.NewHandler(recordsSvc)
	attachmentsH := attachments.NewHandler(attachmentsSvc)
	billingH := billing.NewHandler(billingSvc)
	syncH := syncmod.NewHandler(syncSvc)

	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(httpx.ClientAddress(cfg.TrustedProxies))
	r.Use(middleware.Recoverer)
	r.Use(httpx.RequestLogger)
	r.Use(middleware.Timeout(30 * time.Second))

	// The web app calls this API from its own server, so CORS is not on the
	// critical path. It is enabled for the configured origin anyway so the API
	// stays usable from a browser during development.
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{cfg.WebOrigin},
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := store.Pool.Ping(r.Context()); err != nil {
			httpx.Respond(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded"})
			return
		}
		httpx.Respond(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/v1", func(r chi.Router) {
		// Unauthenticated.
		r.Group(func(r chi.Router) {
			identityH.PublicRoutes(r)
			billingH.PublicRoutes(r)
		})

		// Everything else requires a valid access token.
		r.Group(func(r chi.Router) {
			r.Use(identitySvc.RequireAuth)

			identityH.PrivateRoutes(r)
			billingH.PrivateRoutes(r)
			garageH.TopLevelRoutes(r)
			recordsH.TopLevelRoutes(r)
			attachmentsH.TopLevelRoutes(r)
			syncH.Routes(r)

			r.Route("/vehicles", func(r chi.Router) {
				garageH.CollectionRoutes(r)

				r.Route("/{vehicleID}", func(r chi.Router) {
					garageH.ItemRoutes(r)
					recordsH.VehicleRoutes(r)
					attachmentsH.VehicleRoutes(r)
				})
			})
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.Fail(w, r, httpx.NotFound("endpoint"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.Fail(w, r, &httpx.Error{
			Status:  http.StatusMethodNotAllowed,
			Code:    "method_not_allowed",
			Message: "That method is not allowed on this endpoint.",
		})
	})

	return r, nil
}
