package config

import (
	"strings"
	"testing"
)

func TestBillingConfiguration(t *testing.T) {
	t.Setenv("GARAGE_DATABASE_URL", "unused")
	t.Setenv("GARAGE_JWT_SECRET", strings.Repeat("x", 48))
	t.Setenv("GARAGE_S3_SECRET_ACCESS_KEY", "unused")
	t.Setenv("GARAGE_TRUSTED_PROXIES", "")
	for _, tc := range []struct {
		env, stub, key, hook, price string
		valid                       bool
	}{
		{"production", "false", "", "", "", true},
		{"production", "true", "", "", "", false},
		{"", "true", "", "", "", false},
		{"development", "true", "", "", "", true},
		{"development", "true", "sk_test_x", "whsec_x", "price_x", false},
		{"development", "", "sk_test_x", "whsec_x", "price_x", true},
		{"production", "", "sk_test_x", "whsec_x", "price_x", false},
		{"production", "", "sk_live_x", "whsec_x", "price_x", true},
		{"production", "", "", "whsec_x", "price_x", false},
		{"production", "", "sk_live_x", "", "price_x", false},
		{"production", "", "sk_live_x", "whsec_x", "", false},
	} {
		t.Setenv("GARAGE_ENV", tc.env)
		t.Setenv("GARAGE_BILLING_STUB", tc.stub)
		t.Setenv("GARAGE_STRIPE_SECRET_KEY", tc.key)
		t.Setenv("GARAGE_STRIPE_WEBHOOK_SECRET", tc.hook)
		t.Setenv("GARAGE_STRIPE_PRICE_ID", tc.price)
		cfg, err := Load()
		if (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
		if err == nil && (cfg.Billing.DevelopmentStub != (tc.stub == "true") || cfg.Billing.StripeEnabled() != (tc.key != "")) {
			t.Errorf("wrong billing mode %+v", tc)
		}
	}
}
