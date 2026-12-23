// Package identity owns accounts, credentials and sessions.
package identity

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/httpx"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/units"
)

type Service struct {
	limits *httpx.Limits
	store  *db.Store
	tokens *tokenIssuer
	apple  *appleVerifier
	cfg    config.Auth
}

func NewService(store *db.Store, cfg config.Auth) *Service {
	return &Service{
		limits: httpx.NewLimits(),
		store:  store,
		tokens: newTokenIssuer(cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL),
		apple:  newAppleVerifier(cfg.AppleClientID),
		cfg:    cfg,
	}
}

// Account is the client-facing view. The password hash and Apple subject never
// leave the service.
type Account struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	DistanceUnit string    `json:"distance_unit"`
	Currency     string    `json:"currency"`
	Locale       string    `json:"locale"`
	Tier         string    `json:"tier"`
	HasPassword  bool      `json:"has_password"`
	HasApple     bool      `json:"has_apple"`
	CreatedAt    time.Time `json:"created_at"`
}

func toAccount(row sqlcgen.Account, tier string) Account {
	return Account{
		ID:           row.ID,
		Email:        row.Email,
		DisplayName:  row.DisplayName,
		DistanceUnit: row.DistanceUnit,
		Currency:     row.Currency,
		Locale:       row.Locale,
		Tier:         tier,
		HasPassword:  row.PasswordHash != nil,
		HasApple:     row.AppleSubject != nil,
		CreatedAt:    row.CreatedAt,
	}
}

// Session is what a successful sign-in returns.
type Session struct {
	Account               Account   `json:"account"`
	AccessToken           string    `json:"access_token"`
	AccessTokenExpiresAt  time.Time `json:"access_token_expires_at"`
	RefreshToken          string    `json:"refresh_token"`
	RefreshTokenExpiresAt time.Time `json:"refresh_token_expires_at"`
}

// --- registration & sign-in ---

func (s *Service) Register(ctx context.Context, email, password, displayName, signupCode, userAgent string) (*Session, error) {
	if err := s.checkSignupCode(ctx, signupCode); err != nil {
		return nil, err
	}
	normalized, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, httpx.Internal(fmt.Errorf("hash password: %w", err))
	}

	hashStr := string(hash)
	account, err := s.store.CreateAccount(ctx, sqlcgen.CreateAccountParams{
		Email:        normalized,
		PasswordHash: &hashStr,
		DisplayName:  strings.TrimSpace(displayName),
		DistanceUnit: units.UnitMiles,
		Currency:     "USD",
		Locale:       "en-US",
	})
	if err != nil {
		if db.IsUniqueViolation(err, "accounts_email_key") {
			// Deliberately explicit. Address enumeration is a real concern for
			// consumer apps, but a silent failure here produces far more support
			// load than it prevents, and the sign-in form already reveals the
			// same fact through password reset.
			return nil, httpx.Conflict("email_taken", "An account with that email already exists.")
		}
		return nil, httpx.Internal(fmt.Errorf("create account: %w", err))
	}

	if _, err := s.store.EnsureEntitlement(ctx, account.ID); err != nil {
		return nil, httpx.Internal(fmt.Errorf("ensure entitlement: %w", err))
	}

	return s.startSession(ctx, account, "free", userAgent)
}

func (s *Service) Login(ctx context.Context, email, password, userAgent string) (*Session, error) {
	normalized, err := normalizeEmail(email)
	if err != nil {
		return nil, errInvalidCredentials
	}

	account, err := s.store.GetAccountByEmail(ctx, normalized)
	if err != nil {
		if db.IsNotFound(err) {
			// Spend a comparable amount of time either way so response latency
			// does not reveal whether the address exists.
			bcryptDummyCompare(password)
			return nil, errInvalidCredentials
		}
		return nil, httpx.Internal(fmt.Errorf("lookup account: %w", err))
	}

	if account.PasswordHash == nil {
		bcryptDummyCompare(password)
		return nil, httpx.BadRequest("password_not_set",
			"This account signs in with Apple. Use Sign in with Apple, or set a password first.")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*account.PasswordHash), []byte(password)); err != nil {
		return nil, errInvalidCredentials
	}

	tier := s.tierFor(ctx, account.ID)
	return s.startSession(ctx, account, tier, userAgent)
}

// checkSignupCode gates registration when GARAGE_SIGNUP_CODE is set, turning the
// open signup form into a shared-secret invite.
//
// The comparison is constant time. A byte-by-byte early exit would let anyone
// who can reach the form recover the code one character at a time from response
// latency, which on a home network is a realistic rather than theoretical attack.
func (s *Service) checkSignupCode(ctx context.Context, presented string) error {
	if !s.cfg.SignupRestricted() {
		return nil
	}
	expected := []byte(s.cfg.SignupCode)
	got := []byte(strings.TrimSpace(presented))
	if subtle.ConstantTimeCompare(got, expected) != 1 {
		if _, err := s.limits.Reserve("invite", httpx.ClientIP(ctx), 5, 15*time.Minute); err != nil {
			return err
		}
		return httpx.Invalid(map[string]string{
			"signup_code": "That invite code is not correct.",
		})
	}
	return nil
}

var errInvalidCredentials = httpx.Unauthorized("That email and password combination is not recognised.")

// bcryptDummyCompare burns roughly one bcrypt round so that a missing account
// and a wrong password take similar time.
func bcryptDummyCompare(password string) {
	const dummy = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	_ = bcrypt.CompareHashAndPassword([]byte(dummy), []byte(password))
}

// SignInWithApple verifies an Apple identity token and signs in or creates the
// matching account. Apple only sends the email on the very first authorisation,
// so the subject is the durable key.
func (s *Service) SignInWithApple(ctx context.Context, identityToken, signupCode, userAgent string) (*Session, error) {
	if !s.cfg.AppleEnabled() {
		return nil, &httpx.Error{
			Status:  501,
			Code:    "apple_not_configured",
			Message: "Sign in with Apple is not configured on this server.",
		}
	}

	claims, err := s.apple.verify(ctx, identityToken)
	if err != nil {
		return nil, httpx.Unauthorized("That Apple identity token could not be verified.")
	}

	account, err := s.store.GetAccountByAppleSubject(ctx, &claims.Subject)
	switch {
	case err == nil:
		tier := s.tierFor(ctx, account.ID)
		return s.startSession(ctx, account, tier, userAgent)
	case !db.IsNotFound(err):
		return nil, httpx.Internal(fmt.Errorf("lookup apple account: %w", err))
	}

	// Never infer ownership of a local account from a matching Apple email.
	email, err := verifiedAppleEmail(claims)
	if err != nil {
		return nil, err
	}
	if _, err = s.limits.Reserve("register", httpx.ClientIP(ctx), 5, time.Hour); err != nil {
		return nil, err
	}
	if err = s.checkSignupCode(ctx, signupCode); err != nil {
		return nil, err
	}

	account, err = s.store.CreateAccount(ctx, sqlcgen.CreateAccountParams{
		Email:        email,
		AppleSubject: &claims.Subject,
		DisplayName:  "",
		DistanceUnit: units.UnitMiles,
		Currency:     "USD",
		Locale:       "en-US",
	})
	if err != nil {
		if db.IsUniqueViolation(err, "") {
			return nil, httpx.Conflict("apple_link_required", "Sign in to your existing account to link Apple.")
		}
		return nil, httpx.Internal(fmt.Errorf("create apple account: %w", err))
	}
	if _, err := s.store.EnsureEntitlement(ctx, account.ID); err != nil {
		return nil, httpx.Internal(fmt.Errorf("ensure entitlement: %w", err))
	}
	return s.startSession(ctx, account, "free", userAgent)
}

func verifiedAppleEmail(claims *appleClaims) (string, error) {
	email, err := normalizeEmail(claims.Email)
	if err != nil || !claims.EmailVerified {
		return "", httpx.Forbidden("apple_email_unverified", "A verified Apple email is required.")
	}
	return email, nil
}

// LinkApple requires the bearer session, fresh password confirmation and proof
// of the same email at Apple. SQL prevents both replacement and reassignment.
func (s *Service) LinkApple(ctx context.Context, id uuid.UUID, token, password string) error {
	if !s.cfg.AppleEnabled() {
		return httpx.Forbidden("apple_not_configured", "Apple is disabled.")
	}
	refund, err := s.limits.Reserve("link", id.String(), 5, 15*time.Minute)
	if err != nil {
		return err
	}
	account, err := s.store.GetAccountByID(ctx, id)
	if err != nil {
		return httpx.Internal(err)
	}
	if account.PasswordHash == nil || bcrypt.CompareHashAndPassword([]byte(*account.PasswordHash), []byte(password)) != nil {
		return errInvalidCredentials
	}
	claims, err := s.apple.verify(ctx, token)
	if err != nil {
		return httpx.Unauthorized("Invalid Apple token.")
	}
	email, err := verifiedAppleEmail(claims)
	if err != nil {
		return err
	}
	if email != account.Email {
		return httpx.Forbidden("email_mismatch", "The verified Apple email must match this account.")
	}
	_, err = s.store.LinkAppleSubject(ctx, sqlcgen.LinkAppleSubjectParams{ID: id, AppleSubject: &claims.Subject})
	if db.IsNotFound(err) || db.IsUniqueViolation(err, "") {
		return httpx.Conflict("already_linked", "This account or Apple identity is already linked.")
	}
	if err != nil {
		return httpx.Internal(err)
	}
	refund()
	return nil
}

// --- sessions ---

func (s *Service) startSession(ctx context.Context, account sqlcgen.Account, tier, userAgent string) (*Session, error) {
	return s.issueSession(ctx, s.store.Queries, account, tier, userAgent, uuid.New())
}

func (s *Service) issueSession(ctx context.Context, q *sqlcgen.Queries, account sqlcgen.Account, tier, userAgent string, sessionID uuid.UUID) (*Session, error) {
	accessToken, accessExpiry, err := s.tokens.issueAccessToken(account.ID, tier)
	if err != nil {
		return nil, httpx.Internal(err)
	}

	plaintext, hash, err := newRefreshToken()
	if err != nil {
		return nil, httpx.Internal(err)
	}
	refreshExpiry := time.Now().Add(s.cfg.RefreshTokenTTL)

	if _, err := q.CreateRefreshToken(ctx, sqlcgen.CreateRefreshTokenParams{
		AccountID: account.ID,
		TokenHash: hash,
		SessionID: sessionID,
		ExpiresAt: refreshExpiry,
		UserAgent: truncate(userAgent, 400),
	}); err != nil {
		return nil, httpx.Internal(fmt.Errorf("store refresh token: %w", err))
	}

	return &Session{
		Account:               toAccount(account, tier),
		AccessToken:           accessToken,
		AccessTokenExpiresAt:  accessExpiry,
		RefreshToken:          plaintext,
		RefreshTokenExpiresAt: refreshExpiry,
	}, nil
}

// Refresh rotates a refresh token.
//
// Presenting a token that was already rotated means the token leaked and is
// being replayed, so every session for that account is revoked rather than just
// rejecting the one request.
func (s *Service) Refresh(ctx context.Context, presented, userAgent string) (*Session, error) {
	if presented == "" {
		return nil, httpx.Unauthorized("A refresh token is required.")
	}

	hash := hashRefreshToken(presented)
	var session *Session
	var replay bool
	err := s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		account, err := q.LockRefreshAccount(ctx, hash)
		if err != nil {
			return err
		}
		row, err := q.GetRefreshTokenByHash(ctx, hash)
		if err != nil {
			return err
		}
		if row.RotatedTo != nil || row.RevokedAt != nil {
			// Return the authentication error only after the revocation commits.
			replay = true
			return q.RevokeRefreshTokensForAccount(ctx, account.ID)
		}
		if !time.Now().Before(row.ExpiresAt) {
			return httpx.Unauthorized("That session has expired. Please sign in again.")
		}
		if _, err = s.limits.Reserve("refresh-session", row.SessionID.String(), 30, time.Minute); err != nil {
			return err
		}
		tier := "free"
		ent, err := q.GetEntitlement(ctx, account.ID)
		if err == nil {
			tier = ent.Tier
		} else if !db.IsNotFound(err) {
			return err
		}
		session, err = s.issueSession(ctx, q, account, tier, userAgent, row.SessionID)
		if err != nil {
			return err
		}
		successor, err := q.GetRefreshTokenByHash(ctx, hashRefreshToken(session.RefreshToken))
		if err != nil {
			return err
		}
		n, err := q.RotateRefreshToken(ctx, sqlcgen.RotateRefreshTokenParams{ID: row.ID, RotatedTo: &successor.ID})
		if err != nil {
			return err
		}
		if n != 1 {
			return httpx.Unauthorized("That session is no longer valid.")
		}
		return nil
	})
	if db.IsNotFound(err) || (err == nil && replay) {
		return nil, httpx.Unauthorized("That session is no longer valid. Please sign in again.")
	}
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (s *Service) Logout(ctx context.Context, presented string) error {
	if presented == "" {
		return nil
	}
	hash := hashRefreshToken(presented)
	err := s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		account, err := q.LockRefreshAccount(ctx, hash)
		if err != nil {
			return err
		}
		row, err := q.GetRefreshTokenByHash(ctx, hash)
		if err != nil {
			return err
		}
		return q.RevokeRefreshSession(ctx, sqlcgen.RevokeRefreshSessionParams{SessionID: row.SessionID, AccountID: account.ID})
	})
	if db.IsNotFound(err) {
		return nil
	}
	return err
}

func (s *Service) LogoutEverywhere(ctx context.Context, accountID uuid.UUID) error {
	return s.store.InTx(ctx, func(q *sqlcgen.Queries) error {
		if _, err := q.LockAccountSessions(ctx, accountID); err != nil {
			return err
		}
		return q.RevokeRefreshTokensForAccount(ctx, accountID)
	})
}

// --- profile ---

func (s *Service) Me(ctx context.Context, accountID uuid.UUID) (*Account, error) {
	row, err := s.store.GetAccountByID(ctx, accountID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("account")
		}
		return nil, httpx.Internal(fmt.Errorf("load account: %w", err))
	}
	account := toAccount(row, s.tierFor(ctx, accountID))
	return &account, nil
}

type ProfileUpdate struct {
	DisplayName  *string `json:"display_name"`
	DistanceUnit *string `json:"distance_unit"`
	Currency     *string `json:"currency"`
	Locale       *string `json:"locale"`
}

func (s *Service) UpdateProfile(ctx context.Context, accountID uuid.UUID, in ProfileUpdate) (*Account, error) {
	fields := map[string]string{}

	if in.DistanceUnit != nil {
		normalized := units.NormalizeUnit(*in.DistanceUnit)
		if normalized == "" {
			fields["distance_unit"] = "Must be km or mi."
		} else {
			in.DistanceUnit = &normalized
		}
	}
	if in.Currency != nil {
		code := strings.ToUpper(strings.TrimSpace(*in.Currency))
		if len(code) != 3 {
			fields["currency"] = "Must be a three-letter currency code."
		} else {
			in.Currency = &code
		}
	}
	if in.DisplayName != nil && utf8.RuneCountInString(*in.DisplayName) > 120 {
		fields["display_name"] = "Must be 120 characters or fewer."
	}
	if len(fields) > 0 {
		return nil, httpx.Invalid(fields)
	}

	row, err := s.store.UpdateAccountProfile(ctx, sqlcgen.UpdateAccountProfileParams{
		ID:           accountID,
		DisplayName:  in.DisplayName,
		DistanceUnit: in.DistanceUnit,
		Currency:     in.Currency,
		Locale:       in.Locale,
	})
	if err != nil {
		if db.IsNotFound(err) {
			return nil, httpx.NotFound("account")
		}
		return nil, httpx.Internal(fmt.Errorf("update profile: %w", err))
	}
	account := toAccount(row, s.tierFor(ctx, accountID))
	return &account, nil
}

// tierFor reads the entitlement, defaulting to free. A billing read failing
// should never block a sign-in, so the error is swallowed in favour of the
// least-privileged answer.
func (s *Service) tierFor(ctx context.Context, accountID uuid.UUID) string {
	ent, err := s.store.GetEntitlement(ctx, accountID)
	if err != nil {
		return "free"
	}
	return ent.Tier
}

// --- validation ---

func normalizeEmail(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return "", httpx.Invalid(map[string]string{"email": "Required."})
	}
	if len(trimmed) > 254 {
		return "", httpx.Invalid(map[string]string{"email": "That address is too long."})
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return "", httpx.Invalid(map[string]string{"email": "That does not look like an email address."})
	}
	return trimmed, nil
}

func validatePassword(password string) error {
	switch {
	case utf8.RuneCountInString(password) < 10:
		return httpx.Invalid(map[string]string{"password": "Must be at least 10 characters."})
	case len(password) > 72:
		// bcrypt silently truncates beyond 72 bytes, which would make the tail of
		// a long passphrase meaningless. Reject instead of quietly ignoring it.
		return httpx.Invalid(map[string]string{"password": "Must be 72 bytes or fewer."})
	}
	return nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
