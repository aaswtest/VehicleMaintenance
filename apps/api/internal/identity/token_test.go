package identity

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var testSecret = []byte("test-secret-that-is-long-enough-to-be-valid")

func TestAccessTokenRoundTrip(t *testing.T) {
	issuer := newTokenIssuer(testSecret, 15*time.Minute, time.Hour)
	accountID := uuid.New()

	token, expiresAt, err := issuer.issueAccessToken(accountID, "lifetime")
	if err != nil {
		t.Fatalf("issueAccessToken: %v", err)
	}
	if !expiresAt.After(time.Now()) {
		t.Errorf("expiry %v is not in the future", expiresAt)
	}

	claims, err := issuer.parseAccessToken(token)
	if err != nil {
		t.Fatalf("parseAccessToken: %v", err)
	}
	if claims.Subject != accountID.String() {
		t.Errorf("subject = %q, want %q", claims.Subject, accountID)
	}
	if claims.Tier != "lifetime" {
		t.Errorf("tier = %q, want lifetime", claims.Tier)
	}
}

func TestAccessTokenRejectsWrongSecret(t *testing.T) {
	issuer := newTokenIssuer(testSecret, 15*time.Minute, time.Hour)
	token, _, err := issuer.issueAccessToken(uuid.New(), "free")
	if err != nil {
		t.Fatalf("issueAccessToken: %v", err)
	}

	attacker := newTokenIssuer([]byte("a-different-secret-of-sufficient-length"), 15*time.Minute, time.Hour)
	if _, err := attacker.parseAccessToken(token); err == nil {
		t.Error("a token signed with another secret must be rejected")
	}
}

func TestAccessTokenRejectsExpired(t *testing.T) {
	issuer := newTokenIssuer(testSecret, time.Minute, time.Hour)
	// Issue as though an hour ago, so the token is well past its TTL.
	issuer.now = func() time.Time { return time.Now().Add(-time.Hour) }

	token, _, err := issuer.issueAccessToken(uuid.New(), "free")
	if err != nil {
		t.Fatalf("issueAccessToken: %v", err)
	}

	issuer.now = time.Now
	if _, err := issuer.parseAccessToken(token); err == nil {
		t.Error("an expired token must be rejected")
	}
}

// A token whose header claims alg=none must never be accepted: this is the
// classic JWT bypass, and the algorithm pin in parseAccessToken is what stops it.
func TestAccessTokenRejectsAlgNone(t *testing.T) {
	issuer := newTokenIssuer(testSecret, 15*time.Minute, time.Hour)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    tokenIssuerName,
			Audience:  jwt.ClaimStrings{tokenAudience},
		},
		Tier: "lifetime",
	}
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).
		SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("build unsigned token: %v", err)
	}

	if _, err := issuer.parseAccessToken(unsigned); err == nil {
		t.Error("an alg=none token must be rejected")
	}
}

func TestAccessTokenRejectsWrongAudience(t *testing.T) {
	issuer := newTokenIssuer(testSecret, 15*time.Minute, time.Hour)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   uuid.NewString(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    tokenIssuerName,
			Audience:  jwt.ClaimStrings{"some-other-service"},
		},
	}
	foreign, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testSecret)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	if _, err := issuer.parseAccessToken(foreign); err == nil {
		t.Error("a token minted for another audience must be rejected")
	}
}

func TestRefreshTokenIsHashedNotStored(t *testing.T) {
	plaintext, hash, err := newRefreshToken()
	if err != nil {
		t.Fatalf("newRefreshToken: %v", err)
	}
	if len(plaintext) < 40 {
		t.Errorf("refresh token %q looks too short to be 32 random bytes", plaintext)
	}
	if len(hash) != 32 {
		t.Errorf("hash length = %d, want 32", len(hash))
	}
	if strings.Contains(string(hash), plaintext) {
		t.Error("the stored hash must not contain the plaintext")
	}

	// The same plaintext must hash identically, or lookup by hash cannot work.
	if got := hashRefreshToken(plaintext); string(got) != string(hash) {
		t.Error("hashRefreshToken is not deterministic")
	}
}

func TestRefreshTokensAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		plaintext, _, err := newRefreshToken()
		if err != nil {
			t.Fatalf("newRefreshToken: %v", err)
		}
		if seen[plaintext] {
			t.Fatalf("generated a duplicate refresh token: %s", plaintext)
		}
		seen[plaintext] = true
	}
}
