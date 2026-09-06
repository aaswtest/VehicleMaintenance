-- +goose Up

-- Every table below is *syncable*: it carries a client-generated id, a
-- denormalised account_id, an updated_at maintained by trigger, and a
-- deleted_at tombstone. The delta endpoint keysets on (updated_at, id) scoped
-- by account_id, which is why account_id is repeated rather than joined through
-- the parent vehicle.
--
-- Fields marked DERIVED are owned by the server and rejected on client writes
-- (§09). Phase 1 derives three: vehicles.odometer_meters,
-- maint_items.last_done_*, and service_records.total_cost_cents.

-- Created first so vehicles can reference a photo; the back-references to
-- vehicles and service_records are added once those tables exist.
CREATE TABLE attachments (
    id                uuid PRIMARY KEY,
    account_id        uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    vehicle_id        uuid,
    service_record_id uuid,
    kind              text        NOT NULL,
    object_key        text        NOT NULL,
    mime              text        NOT NULL,
    byte_size         bigint      NOT NULL DEFAULT 0,
    sha256            bytea,
    original_filename text        NOT NULL DEFAULT '',
    status            text        NOT NULL DEFAULT 'pending',
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    deleted_at        timestamptz,

    CONSTRAINT attachments_object_key_key UNIQUE (object_key),
    CONSTRAINT attachments_kind_check CHECK (kind IN ('vehicle_photo', 'receipt', 'document')),
    CONSTRAINT attachments_status_check CHECK (status IN ('pending', 'uploaded', 'failed'))
);

CREATE TABLE vehicles (
    id                   uuid PRIMARY KEY,
    account_id           uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    nickname             text        NOT NULL,
    -- Nullable by design: a project car with a swapped engine or no usable VIN is
    -- a first-class citizen (§01).
    vin                  text,
    -- What a schedule pack binds to from Phase 2 — never the VIN.
    platform_key         text        NOT NULL DEFAULT '',
    make                 text        NOT NULL DEFAULT '',
    model                text        NOT NULL DEFAULT '',
    model_year           integer,
    trim                 text        NOT NULL DEFAULT '',
    engine               text        NOT NULL DEFAULT '',
    body_style           text        NOT NULL DEFAULT '',
    plate                text        NOT NULL DEFAULT '',
    tire_size            text        NOT NULL DEFAULT '',
    purchase_date        date,
    purchase_price_cents bigint,
    currency             char(3)     NOT NULL DEFAULT 'USD',
    -- DERIVED from the newest odometer_reading.
    odometer_meters      bigint      NOT NULL DEFAULT 0,
    duty_cycle           text        NOT NULL DEFAULT 'normal',
    status               text        NOT NULL DEFAULT 'active',
    notes                text        NOT NULL DEFAULT '',
    photo_attachment_id  uuid        REFERENCES attachments (id) ON DELETE SET NULL,
    -- Cached raw NHTSA vPIC response, so a decode is never repeated.
    vin_decoded          jsonb,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    deleted_at           timestamptz,

    CONSTRAINT vehicles_duty_cycle_check CHECK (duty_cycle IN ('normal', 'severe')),
    CONSTRAINT vehicles_status_check CHECK (status IN ('active', 'sold', 'archived')),
    CONSTRAINT vehicles_model_year_check CHECK (model_year IS NULL OR (model_year BETWEEN 1885 AND 2100)),
    CONSTRAINT vehicles_odometer_check CHECK (odometer_meters >= 0)
);

CREATE TABLE odometer_readings (
    id                uuid PRIMARY KEY,
    account_id        uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    vehicle_id        uuid        NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    recorded_on       date        NOT NULL,
    odometer_meters   bigint      NOT NULL,
    source            text        NOT NULL DEFAULT 'manual',
    service_record_id uuid,
    note              text        NOT NULL DEFAULT '',
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    deleted_at        timestamptz,

    CONSTRAINT odometer_readings_source_check CHECK (source IN ('manual', 'service_record', 'import')),
    CONSTRAINT odometer_readings_value_check CHECK (odometer_meters >= 0)
);

CREATE TABLE maint_items (
    id               uuid PRIMARY KEY,
    account_id       uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    vehicle_id       uuid        NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    service_def_id   uuid        NOT NULL REFERENCES service_defs (id),
    -- Overrides service_defs.name for display when non-empty.
    name             text        NOT NULL DEFAULT '',
    -- Dual interval: either may be null, but not both.
    interval_months  integer,
    interval_meters  bigint,
    severe_only      boolean     NOT NULL DEFAULT false,
    -- 'custom' in Phase 1. Phase 2 adds 'pack' and 'pack_override' so the pack
    -- baseline is never lost when a user edits an interval.
    source           text        NOT NULL DEFAULT 'custom',
    pack_item_id     uuid,
    -- DERIVED from the newest confirmed service_record satisfying this item.
    last_done_on     date,
    last_done_meters bigint,
    notes            text        NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    deleted_at       timestamptz,

    CONSTRAINT maint_items_source_check CHECK (source IN ('custom', 'pack', 'pack_override')),
    CONSTRAINT maint_items_interval_present_check CHECK (interval_months IS NOT NULL OR interval_meters IS NOT NULL),
    CONSTRAINT maint_items_interval_positive_check CHECK (
        (interval_months IS NULL OR interval_months > 0) AND
        (interval_meters IS NULL OR interval_meters > 0)
    )
);

-- One vehicle should not track the same catalogue item twice.
CREATE UNIQUE INDEX maint_items_vehicle_service_def_uniq
    ON maint_items (vehicle_id, service_def_id, name)
    WHERE deleted_at IS NULL;

CREATE TABLE service_records (
    id                uuid PRIMARY KEY,
    account_id        uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    vehicle_id        uuid        NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    performed_on      date        NOT NULL,
    odometer_meters   bigint,
    performed_by      text        NOT NULL DEFAULT '',
    vendor            text        NOT NULL DEFAULT '',
    labor_cost_cents  bigint      NOT NULL DEFAULT 0,
    currency          char(3)     NOT NULL DEFAULT 'USD',
    notes             text        NOT NULL DEFAULT '',
    -- draft -> confirmed. Only a confirmed record resets its maintenance items.
    state             text        NOT NULL DEFAULT 'draft',
    confirmed_at      timestamptz,
    -- DERIVED: labor_cost_cents + sum(part_lines).
    total_cost_cents  bigint      NOT NULL DEFAULT 0,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    deleted_at        timestamptz,

    CONSTRAINT service_records_state_check CHECK (state IN ('draft', 'confirmed')),
    CONSTRAINT service_records_odometer_check CHECK (odometer_meters IS NULL OR odometer_meters >= 0),
    CONSTRAINT service_records_labor_check CHECK (labor_cost_cents >= 0)
);

ALTER TABLE attachments
    ADD CONSTRAINT attachments_vehicle_id_fkey
        FOREIGN KEY (vehicle_id) REFERENCES vehicles (id) ON DELETE CASCADE,
    ADD CONSTRAINT attachments_service_record_id_fkey
        FOREIGN KEY (service_record_id) REFERENCES service_records (id) ON DELETE CASCADE;

ALTER TABLE odometer_readings
    ADD CONSTRAINT odometer_readings_service_record_id_fkey
        FOREIGN KEY (service_record_id) REFERENCES service_records (id) ON DELETE CASCADE;

-- Which maintenance items a record satisfies. A record may satisfy several
-- (an oil service that also rotated the tires).
CREATE TABLE service_record_items (
    service_record_id uuid        NOT NULL REFERENCES service_records (id) ON DELETE CASCADE,
    maint_item_id     uuid        NOT NULL REFERENCES maint_items (id) ON DELETE CASCADE,
    account_id        uuid        NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    created_at        timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (service_record_id, maint_item_id)
);

CREATE TABLE part_lines (
    id                uuid PRIMARY KEY,
    account_id        uuid          NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    service_record_id uuid          NOT NULL REFERENCES service_records (id) ON DELETE CASCADE,
    description       text        NOT NULL,
    part_number       text        NOT NULL DEFAULT '',
    -- Thousandths of a unit, so 2.5 litres of oil is 2500. Keeps every numeric
    -- column an exact integer, same rule as money (cents) and distance (metres).
    quantity_milli    bigint      NOT NULL DEFAULT 1000,
    unit_cost_cents   bigint      NOT NULL DEFAULT 0,
    currency          char(3)     NOT NULL DEFAULT 'USD',
    position          integer     NOT NULL DEFAULT 0,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    deleted_at        timestamptz,

    CONSTRAINT part_lines_quantity_check CHECK (quantity_milli > 0),
    CONSTRAINT part_lines_unit_cost_check CHECK (unit_cost_cents >= 0)
);

-- Parent lookups.
CREATE INDEX attachments_vehicle_id_idx           ON attachments (vehicle_id) WHERE deleted_at IS NULL;
CREATE INDEX attachments_service_record_id_idx    ON attachments (service_record_id) WHERE deleted_at IS NULL;
CREATE INDEX vehicles_account_id_idx              ON vehicles (account_id) WHERE deleted_at IS NULL;
CREATE INDEX odometer_readings_vehicle_id_idx     ON odometer_readings (vehicle_id, recorded_on DESC) WHERE deleted_at IS NULL;
CREATE INDEX maint_items_vehicle_id_idx           ON maint_items (vehicle_id) WHERE deleted_at IS NULL;
CREATE INDEX service_records_vehicle_id_idx       ON service_records (vehicle_id, performed_on DESC) WHERE deleted_at IS NULL;
CREATE INDEX service_record_items_maint_item_idx  ON service_record_items (maint_item_id);
CREATE INDEX part_lines_service_record_id_idx     ON part_lines (service_record_id) WHERE deleted_at IS NULL;

-- Delta sync keyset. Tombstones must be visible to sync, so these are NOT
-- partial on deleted_at.
CREATE INDEX vehicles_sync_idx          ON vehicles (account_id, updated_at, id);
CREATE INDEX odometer_readings_sync_idx ON odometer_readings (account_id, updated_at, id);
CREATE INDEX maint_items_sync_idx       ON maint_items (account_id, updated_at, id);
CREATE INDEX service_records_sync_idx   ON service_records (account_id, updated_at, id);
CREATE INDEX part_lines_sync_idx        ON part_lines (account_id, updated_at, id);
CREATE INDEX attachments_sync_idx       ON attachments (account_id, updated_at, id);

CREATE TRIGGER attachments_set_updated_at        BEFORE UPDATE ON attachments        FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER vehicles_set_updated_at           BEFORE UPDATE ON vehicles           FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER odometer_readings_set_updated_at  BEFORE UPDATE ON odometer_readings  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER maint_items_set_updated_at        BEFORE UPDATE ON maint_items        FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER service_records_set_updated_at    BEFORE UPDATE ON service_records    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER part_lines_set_updated_at         BEFORE UPDATE ON part_lines         FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE part_lines;
DROP TABLE service_record_items;
ALTER TABLE odometer_readings DROP CONSTRAINT odometer_readings_service_record_id_fkey;
ALTER TABLE attachments DROP CONSTRAINT attachments_vehicle_id_fkey;
ALTER TABLE attachments DROP CONSTRAINT attachments_service_record_id_fkey;
DROP TABLE service_records;
DROP TABLE maint_items;
DROP TABLE odometer_readings;
DROP TABLE vehicles;
DROP TABLE attachments;
