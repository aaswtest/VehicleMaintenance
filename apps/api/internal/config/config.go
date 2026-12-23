// Package config loads runtime configuration from the environment.
//
// Everything is read once at startup and validated eagerly: a misconfigured
// process should fail immediately rather than at the first request that happens
// to need the missing value.
package config

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	TrustedProxies []netip.Prefix
	Env            string
	HTTPAddr       string
	WebOrigin      string
	Database       Database
	Auth           Auth
	S3             S3
	Billing        Billing
	VPICBase       string
	LogLevel       string
}

type Database struct {
	URL         string
	MaxConns    int32
	MinConns    int32
	MaxConnIdle time.Duration
}

type Auth struct {
	JWTSecret       []byte
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	AppleClientID   string
	AppleTeamID     string
	AppleKeyID      string
	ApplePrivateKey string
	// SignupCode, when set, gates registration behind a shared secret. It is the
	// smallest thing that turns an open signup form into an invite: adequate for
	// a household or a private beta, and explicitly not a per-person invite
	// system (that needs a table and a way to send mail, neither of which exists).
	SignupCode string
}

// SignupRestricted reports whether registration requires an invite code.
func (a Auth) SignupRestricted() bool { return a.SignupCode != "" }

// AppleEnabled reports whether Sign in with Apple is configured. When it is not,
// the route is still mounted but returns 501 rather than failing at startup —
// Phase 1 development does not require Apple credentials.
func (a Auth) AppleEnabled() bool { return a.AppleClientID != "" }

type S3 struct {
	Endpoint     string
	Region       string
	Bucket       string
	AccessKey    string
	SecretKey    string
	UsePathStyle bool
}

type Billing struct {
	DevelopmentStub     bool
	Live                bool
	StripeSecretKey     string
	StripeWebhookSecret string
	StripePriceID       string
	FreeTierVehicles    int
}

func (b Billing) StripeEnabled() bool {
	return b.StripeSecretKey != "" && b.StripePriceID != "" && b.StripeWebhookSecret != ""
}

func Load() (Config, error) {
	cfg := Config{
		Env: env("GARAGE_ENV", "development"),
		// 8081 rather than 8080 on purpose: 8080 is the single most contended
		// port on a developer machine, and a second service already bound to
		// 127.0.0.1:8080 will silently win for localhost traffic while this one
		// still binds the wildcard — producing responses from the wrong backend.
		HTTPAddr:  env("GARAGE_HTTP_ADDR", "127.0.0.1:8081"),
		WebOrigin: env("GARAGE_WEB_ORIGIN", "http://localhost:3000"),
		LogLevel:  env("GARAGE_LOG_LEVEL", "info"),
		VPICBase:  env("GARAGE_VPIC_BASE_URL", "https://vpic.nhtsa.dot.gov/api/vehicles"),
		Database: Database{
			URL:         env("GARAGE_DATABASE_URL", ""),
			MaxConns:    int32(envInt("GARAGE_DB_MAX_CONNS", 10)),
			MinConns:    int32(envInt("GARAGE_DB_MIN_CONNS", 1)),
			MaxConnIdle: envDuration("GARAGE_DB_MAX_CONN_IDLE", 5*time.Minute),
		},
		Auth: Auth{
			JWTSecret:       []byte(env("GARAGE_JWT_SECRET", "")),
			AccessTokenTTL:  envDuration("GARAGE_ACCESS_TOKEN_TTL", 15*time.Minute),
			RefreshTokenTTL: envDuration("GARAGE_REFRESH_TOKEN_TTL", 720*time.Hour),
			AppleClientID:   env("GARAGE_APPLE_CLIENT_ID", ""),
			AppleTeamID:     env("GARAGE_APPLE_TEAM_ID", ""),
			AppleKeyID:      env("GARAGE_APPLE_KEY_ID", ""),
			ApplePrivateKey: env("GARAGE_APPLE_PRIVATE_KEY", ""),
			SignupCode:      env("GARAGE_SIGNUP_CODE", ""),
		},
		S3: S3{
			Endpoint:     env("GARAGE_S3_ENDPOINT", ""),
			Region:       env("GARAGE_S3_REGION", "us-east-1"),
			Bucket:       env("GARAGE_S3_BUCKET", "garage-attachments"),
			AccessKey:    env("GARAGE_S3_ACCESS_KEY_ID", ""),
			SecretKey:    env("GARAGE_S3_SECRET_ACCESS_KEY", ""),
			UsePathStyle: envBool("GARAGE_S3_USE_PATH_STYLE", true),
		},
		Billing: Billing{
			StripeSecretKey:     env("GARAGE_STRIPE_SECRET_KEY", ""),
			StripeWebhookSecret: env("GARAGE_STRIPE_WEBHOOK_SECRET", ""),
			StripePriceID:       env("GARAGE_STRIPE_PRICE_ID", ""),
			FreeTierVehicles:    envInt("GARAGE_FREE_TIER_VEHICLE_LIMIT", 2),
		},
	}

	for _, cidr := range strings.Split(os.Getenv("GARAGE_TRUSTED_PROXIES"), ",") {
		if strings.TrimSpace(cidr) == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(strings.TrimSpace(cidr))
		if err != nil {
			return Config{}, fmt.Errorf("invalid GARAGE_TRUSTED_PROXIES: %w", err)
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, prefix)
	}
	cfg.Billing.Live = cfg.Env == "production"
	cfg.Billing.DevelopmentStub = envBool("GARAGE_BILLING_STUB", false)
	if cfg.Billing.DevelopmentStub && os.Getenv("GARAGE_ENV") != "development" {
		return Config{}, fmt.Errorf("GARAGE_BILLING_STUB requires explicit GARAGE_ENV=development")
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	var problems []string
	if c.Database.URL == "" {
		problems = append(problems, "GARAGE_DATABASE_URL is required")
	}
	if len(c.Auth.JWTSecret) < 32 {
		problems = append(problems, "GARAGE_JWT_SECRET must be at least 32 bytes")
	}
	if c.Env == "production" {
		if strings.Contains(string(c.Auth.JWTSecret), "dev-only") {
			problems = append(problems, "GARAGE_JWT_SECRET is still the development placeholder")
		}
		if c.S3.SecretKey == "" {
			problems = append(problems, "GARAGE_S3_SECRET_ACCESS_KEY is required in production")
		}
	}
	b := c.Billing
	if b.StripeSecretKey != "" || b.StripePriceID != "" || b.StripeWebhookSecret != "" {
		if b.DevelopmentStub || !b.StripeEnabled() {
			problems = append(problems, "Stripe requires secret key, webhook secret and price ID together with billing stub disabled")
		}
		mode := "test"
		if c.Env == "production" {
			mode = "live"
		}
		if !(strings.HasPrefix(b.StripeSecretKey, "sk_"+mode+"_") || strings.HasPrefix(b.StripeSecretKey, "rk_"+mode+"_")) || !strings.HasPrefix(b.StripePriceID, "price_") || !strings.HasPrefix(b.StripeWebhookSecret, "whsec_") {
			problems = append(problems, "invalid Stripe configuration for "+mode+" mode")
		}
	}
	if c.Billing.FreeTierVehicles < 0 {
		problems = append(problems, "GARAGE_FREE_TIER_VEHICLE_LIMIT must not be negative")
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid configuration:\n  - %s", strings.Join(problems, "\n  - "))
	}
	return nil
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func envDuration(key string, fallback time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}
