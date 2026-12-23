package identity

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/testdb"
	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func routes(s *Service) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.ClientAddress(nil))
	h := NewHandler(s)
	h.PublicRoutes(r)
	r.Group(func(r chi.Router) { r.Use(s.RequireAuth); h.PrivateRoutes(r) })
	return r
}
func post(t *testing.T, r http.Handler, path, ip, access string, body any, want int) Session {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", path, bytes.NewReader(data))
	req.RemoteAddr = ip + ":3333"
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s got %d want %d", path, w.Code, want)
	}
	if want == 429 && w.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
	var session Session
	if want == 200 || want == 201 {
		if err := json.Unmarshal(w.Body.Bytes(), &session); err != nil {
			t.Fatal(err)
		}
	}
	return session
}

func TestAuthLimits(t *testing.T) {
	s := NewService(nil, config.Auth{SignupCode: "invite"})
	r := routes(s)
	for i := range 5 {
		post(t, r, "/auth/register", "192.0.2.1", "", registerRequest{}, 422)
		post(t, r, "/auth/login", fmt.Sprintf("192.0.2.%d", i+1), "", loginRequest{Email: " BAD "}, 401)
	}
	post(t, r, "/auth/register", "192.0.2.1", "", registerRequest{}, 429)
	post(t, r, "/auth/login", "192.0.2.7", "", loginRequest{Email: "bad"}, 429)
	for i := range 30 {
		post(t, r, "/auth/login", "192.0.2.10", "", loginRequest{Email: fmt.Sprint(i)}, 401)
	}
	post(t, r, "/auth/login", "192.0.2.10", "", loginRequest{}, 429)
	for range 15 {
		post(t, r, "/auth/apple", "192.0.2.1", "", appleRequest{}, 501)
	}
	post(t, r, "/auth/apple", "192.0.2.1", "", appleRequest{}, 429)
	post(t, r, "/me/apple", "192.0.2.1", "", nil, 401)
}

func TestAppleLinkAndSessionLimits(t *testing.T) {
	store := testdb.Open(t)
	s := NewService(store, config.Auth{AppleClientID: "client", SignupCode: "invite", JWTSecret: bytes.Repeat([]byte{1}, 48), AccessTokenTTL: time.Hour, RefreshTokenTTL: time.Hour})
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s.apple.keys["test"] = &key.PublicKey
	s.apple.fetchedAt = time.Now()
	id := uuid.NewString()
	email := id + "@example.com"
	token := func(subject, email string, verified bool) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": appleIssuer, "aud": "client", "exp": time.Now().Add(time.Hour).Unix(), "sub": subject, "email": email, "email_verified": verified})
		tok.Header["kid"] = "test"
		signed, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	r := routes(s)
	const ip = "192.0.2.1"
	password := uuid.NewString()
	local := post(t, r, "/auth/register", ip, "", registerRequest{Email: email, Password: password, SignupCode: "invite"}, 201)
	apple := func(tok, invite string, status int) Session {
		return post(t, r, "/auth/apple", ip, "", appleRequest{IdentityToken: tok, SignupCode: invite}, status)
	}
	link := func(tok, pass string, status int) {
		post(t, r, "/me/apple", ip, local.AccessToken, map[string]string{"identity_token": tok, "password": pass}, status)
	}
	signed := token(id, email, true)
	apple(token(id, email, false), "invite", 403)
	apple(signed, "", 422)
	apple(signed, "invite", 409)
	link(signed, "wrong", 401)
	link(token(id, email, false), password, 403)
	link(token(id, "other@example.com", true), password, 403)
	link(signed, password, 204)
	link(token(id+"2", email, true), password, 409)
	returning := apple(token(id, "", false), "", 200)
	if returning.Account.ID != local.Account.ID {
		t.Fatal("changed identity")
	}
	other := token(id+"3", "other"+email, true)
	apple(other, "", 422)
	created := apple(other, "invite", 200)
	if created.Account.ID == local.Account.ID {
		t.Fatal("unexpected link")
	}
	// An Apple subject bound to the other account cannot be reassigned,
	// even if the signed email changes to match a new local account.
	thirdEmail := "third" + email
	third, err := s.Register(t.Context(), thirdEmail, password, "", "invite", "")
	if err != nil {
		t.Fatal(err)
	}
	post(t, r, "/me/apple", ip, third.AccessToken, map[string]string{"identity_token": token(id+"3", thirdEmail, true), "password": password}, 409)
	for range 6 {
		post(t, r, "/auth/login", ip, "", loginRequest{Email: strings.ToUpper(email), Password: password}, 200)
	}
	for range 30 {
		local = post(t, r, "/auth/refresh", ip, "", refreshRequest{RefreshToken: local.RefreshToken}, 200)
	}
	post(t, r, "/auth/refresh", ip, "", refreshRequest{RefreshToken: local.RefreshToken}, 429)
	post(t, r, "/auth/refresh", ip, "", refreshRequest{RefreshToken: returning.RefreshToken}, 200)
}

func TestInvalidInviteLimit(t *testing.T) {
	s := NewService(nil, config.Auth{SignupCode: "expected"})
	for range 5 {
		if err := s.checkSignupCode(t.Context(), "incorrect"); err == nil {
			t.Fatal("invalid invite accepted")
		}
	}
	err := s.checkSignupCode(t.Context(), "incorrect")
	if e, ok := err.(*httpx.Error); !ok || e.Status != 429 {
		t.Fatal("invite attempts not throttled")
	}
}

func TestAccountLimitAcrossSessions(t *testing.T) {
	s := NewService(testdb.Open(t), config.Auth{JWTSecret: bytes.Repeat([]byte{2}, 48), AccessTokenTTL: time.Hour, RefreshTokenTTL: time.Hour})
	session, err := s.Register(t.Context(), uuid.NewString()+"@example.com", uuid.NewString(), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := s.tokens.issueAccessToken(session.Account.ID, "free")
	if err != nil {
		t.Fatal(err)
	}
	r := routes(s)
	for i := range 121 {
		req := httptest.NewRequest("GET", "/me", nil)
		if i < 60 {
			req.Header.Set("Authorization", "Bearer "+session.AccessToken)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if (i < 120 && w.Code != 200) || (i == 120 && w.Code != 429) {
			t.Fatalf("request %d: %d", i+1, w.Code)
		}
	}
}
