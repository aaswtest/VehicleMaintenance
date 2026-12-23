package identity

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
)

// Handler exposes the identity routes.
//
// The API is purely token-based: it sets no cookies. The web app holds the
// session in its own first-party cookie and calls this API server-side with a
// bearer token, which keeps the browser same-origin and takes CORS and
// cross-site cookie rules out of the picture entirely.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// PublicRoutes mounts the unauthenticated endpoints.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.With(h.svc.limits.ByIP("register", 5, time.Hour)).Post("/auth/register", h.register)
	r.With(h.svc.limits.ByIP("login", 30, 15*time.Minute)).Post("/auth/login", h.login)
	r.With(h.svc.limits.ByIP("apple", 15, time.Minute)).Post("/auth/apple", h.apple)
	r.With(h.svc.limits.ByIP("refresh", 120, time.Minute)).Post("/auth/refresh", h.refresh)
	r.With(h.svc.limits.ByIP("logout", 120, time.Minute)).Post("/auth/logout", h.logout)
}

// PrivateRoutes mounts the endpoints that require a valid access token.
func (h *Handler) PrivateRoutes(r chi.Router) {
	r.Get("/me", h.me)
	r.Post("/me/apple", h.linkApple)
	r.Patch("/me", h.updateMe)
	r.Post("/me/logout-all", h.logoutAll)
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
	// Required only when the server sets GARAGE_SIGNUP_CODE.
	SignupCode string `json:"signup_code"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	session, err := h.svc.Register(r.Context(), req.Email, req.Password, req.DisplayName, req.SignupCode, r.UserAgent())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusCreated, session)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	refund, err := h.svc.limits.Reserve("login-email", strings.ToLower(strings.TrimSpace(req.Email)), 5, 15*time.Minute)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	session, err := h.svc.Login(r.Context(), req.Email, req.Password, r.UserAgent())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	refund()
	httpx.Respond(w, http.StatusOK, session)
}

type appleRequest struct {
	SignupCode    string `json:"signup_code"`
	IdentityToken string `json:"identity_token"`
}

func (h *Handler) apple(w http.ResponseWriter, r *http.Request) {
	var req appleRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	session, err := h.svc.SignInWithApple(r.Context(), req.IdentityToken, req.SignupCode, r.UserAgent())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, session)
}

func (h *Handler) linkApple(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IdentityToken string `json:"identity_token"`
		Password      string `json:"password"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.LinkApple(r.Context(), httpx.MustAccountID(r.Context()), req.IdentityToken, req.Password); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	session, err := h.svc.Refresh(r.Context(), req.RefreshToken, r.UserAgent())
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, session)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := h.svc.Logout(r.Context(), req.RefreshToken); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	account, err := h.svc.Me(r.Context(), httpx.MustAccountID(r.Context()))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, account)
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	var req ProfileUpdate
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	account, err := h.svc.UpdateProfile(r.Context(), httpx.MustAccountID(r.Context()), req)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusOK, account)
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.LogoutEverywhere(r.Context(), httpx.MustAccountID(r.Context())); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.Respond(w, http.StatusNoContent, nil)
}

// RequireAuth rejects requests without a valid access token and puts the
// account id on the context for downstream handlers.
//
// The account is confirmed to still exist on every request. A valid signature
// and an unexpired claim only prove the token was minted here and is recent —
// not that its subject still exists. Without this check, a token for a deleted
// account kept working for the rest of its 15-minute life: reads succeeded
// against an empty garage, /me returned a confusing 404, and writes failed as
// foreign-key violations surfaced as 500s.
//
// The cost is one indexed primary-key lookup per authenticated request. If that
// ever shows up in a profile, the answer is a short-TTL cache keyed by account
// id — not removing the check.
func (s *Service) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := bearerToken(r)
		if raw == "" {
			httpx.Fail(w, r, httpx.Unauthorized("An access token is required."))
			return
		}

		claims, err := s.tokens.parseAccessToken(raw)
		if err != nil {
			httpx.Fail(w, r, httpx.Unauthorized("That access token is not valid or has expired."))
			return
		}

		accountID, err := uuid.Parse(claims.Subject)
		if err != nil {
			httpx.Fail(w, r, httpx.Unauthorized("That access token is malformed."))
			return
		}

		if _, err := s.limits.Reserve("account", accountID.String(), 120, time.Minute); err != nil {
			httpx.Fail(w, r, err)
			return
		}
		exists, err := s.store.AccountExists(r.Context(), accountID)
		if err != nil {
			httpx.Fail(w, r, httpx.Internal(fmt.Errorf("verify account still exists: %w", err)))
			return
		}
		if !exists {
			httpx.Fail(w, r, httpx.Unauthorized("That session is no longer valid. Please sign in again."))
			return
		}

		ctx := httpx.WithAccountID(r.Context(), accountID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}
