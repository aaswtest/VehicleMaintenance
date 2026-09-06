-- +goose Up

-- Maintains updated_at on every syncable table. The delta sync endpoint keysets
-- on (updated_at, id), so this value must never be client-controlled.
-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TABLE accounts (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Stored already normalised to lower case by the identity module.
    email           text        NOT NULL,
    password_hash   text,
    apple_subject   text,
    display_name    text        NOT NULL DEFAULT '',
    -- Display preferences. Canonical storage is always metric + minor currency
    -- units; these only drive rendering.
    distance_unit   text        NOT NULL DEFAULT 'km',
    currency        char(3)     NOT NULL DEFAULT 'USD',
    locale          text        NOT NULL DEFAULT 'en-US',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT accounts_email_key UNIQUE (email),
    CONSTRAINT accounts_apple_subject_key UNIQUE (apple_subject),
    CONSTRAINT accounts_distance_unit_check CHECK (distance_unit IN ('km', 'mi')),
    -- An account must be reachable by at least one credential.
    CONSTRAINT accounts_credential_check CHECK (password_hash IS NOT NULL OR apple_subject IS NOT NULL)
);

CREATE TRIGGER accounts_set_updated_at BEFORE UPDATE ON accounts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Opaque, rotating refresh tokens. Only the SHA-256 of the token is stored, so
-- a database leak does not yield usable credentials.
CREATE TABLE refresh_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id   uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    token_hash   bytea       NOT NULL,
    -- Set when this token is exchanged for a new one; lets us detect replay of a
    -- token that was already rotated.
    rotated_to   uuid        REFERENCES refresh_tokens (id) ON DELETE SET NULL,
    revoked_at   timestamptz,
    expires_at   timestamptz NOT NULL,
    user_agent   text        NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT refresh_tokens_token_hash_key UNIQUE (token_hash)
);

CREATE INDEX refresh_tokens_account_id_idx ON refresh_tokens (account_id);
CREATE INDEX refresh_tokens_expires_at_idx ON refresh_tokens (expires_at);

-- Mirror of the purchase state. Phase 1 writes this from the Stripe webhook;
-- Phase 4 adds StoreKit via RevenueCat against the same row.
CREATE TABLE entitlements (
    account_id   uuid PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    tier         text        NOT NULL DEFAULT 'free',
    source       text        NOT NULL DEFAULT 'none',
    external_ref text        NOT NULL DEFAULT '',
    unlocked_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT entitlements_tier_check CHECK (tier IN ('free', 'lifetime')),
    CONSTRAINT entitlements_source_check CHECK (source IN ('none', 'stripe', 'appstore', 'manual'))
);

CREATE TRIGGER entitlements_set_updated_at BEFORE UPDATE ON entitlements
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE entitlements;
DROP TABLE refresh_tokens;
DROP TABLE accounts;
DROP FUNCTION set_updated_at();
