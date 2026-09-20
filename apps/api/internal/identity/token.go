package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Claims is the access-token payload.
//
// Tier is informational only — useful when reading a token during debugging,
// and never a basis for authorization. It is fixed when the token is minted, so
// it is stale the moment an account's entitlement changes; anything that gates
// on the tier reads the entitlements table instead. The account id is the only
// claim here that is safe to trust for the token's whole life.
type Claims struct {
	jwt.RegisteredClaims
	Tier string `json:"tier"`
}

type tokenIssuer struct {
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

func newTokenIssuer(secret []byte, accessTTL, refreshTTL time.Duration) *tokenIssuer {
	return &tokenIssuer{secret: secret, accessTTL: accessTTL, refreshTTL: refreshTTL, now: time.Now}
}

func (t *tokenIssuer) issueAccessToken(accountID uuid.UUID, tier string) (string, time.Time, error) {
	now := t.now()
	expiresAt := now.Add(t.accessTTL)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   accountID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			ID:        uuid.NewString(),
			Issuer:    tokenIssuerName,
			Audience:  jwt.ClaimStrings{tokenAudience},
		},
		Tier: tier,
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, expiresAt, nil
}

const (
	tokenIssuerName = "garage-logbook"
	tokenAudience   = "garage-logbook-api"
)

var errInvalidToken = errors.New("invalid access token")

func (t *tokenIssuer) parseAccessToken(raw string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(token *jwt.Token) (any, error) {
		// Pin the algorithm: without this a token signed with "none" or an
		// asymmetric key would be accepted.
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method %v", token.Header["alg"])
		}
		return t.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuerName),
		jwt.WithAudience(tokenAudience),
	)
	if err != nil {
		return nil, errInvalidToken
	}
	return claims, nil
}

// newRefreshToken returns the value handed to the client and the SHA-256 stored
// in the database. The plaintext is never persisted, so a database leak yields
// no usable session.
func newRefreshToken() (plaintext string, hash []byte, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("generate refresh token: %w", err)
	}
	plaintext = base64.RawURLEncoding.EncodeToString(buf)
	return plaintext, hashRefreshToken(plaintext), nil
}

func hashRefreshToken(plaintext string) []byte {
	sum := sha256.Sum256([]byte(plaintext))
	return sum[:]
}
