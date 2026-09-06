-- +goose Up

-- The canonical service catalogue is first-party and fixed (§07). Everything a
-- user or, from Phase 2, a community schedule pack contributes maps onto one of
-- these rows, so "oil service" and "Olwechsel" resolve to the same item.
--
-- IDs are hardcoded rather than generated: they are referenced by seeded schedule
-- packs and must be identical in every environment.
CREATE TABLE service_defs (
    id                     uuid PRIMARY KEY,
    key                    text        NOT NULL,
    name                   text        NOT NULL,
    category               text        NOT NULL,
    -- Non-binding hints used to prefill the "add item" form. The authoritative
    -- interval always lives on maint_items.
    hint_interval_months   integer,
    hint_interval_meters   bigint,
    -- Whether a severe-duty cycle materially shortens this item's interval.
    severe_duty_sensitive  boolean     NOT NULL DEFAULT false,
    sort_order             integer     NOT NULL DEFAULT 1000,
    created_at             timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT service_defs_key_key UNIQUE (key),
    CONSTRAINT service_defs_category_check CHECK (category IN (
        'engine', 'brakes', 'drivetrain', 'cooling', 'filters',
        'tires', 'electrical', 'suspension', 'body', 'inspection', 'other'
    )),
    CONSTRAINT service_defs_interval_positive_check CHECK (
        (hint_interval_months IS NULL OR hint_interval_months > 0) AND
        (hint_interval_meters IS NULL OR hint_interval_meters > 0)
    )
);

CREATE INDEX service_defs_category_idx ON service_defs (category, sort_order);

-- Distances are canonical metric, stored in metres so that a mile value entered
-- by the user round-trips exactly (1 mi = 1609.344 m).
INSERT INTO service_defs (id, key, name, category, hint_interval_months, hint_interval_meters, severe_duty_sensitive, sort_order) VALUES
    ('00000001-0000-4000-8000-000000000001', 'engine-oil-and-filter',  'Engine Oil & Filter',        'engine',     12,  10000000,  true,   10),
    ('00000001-0000-4000-8000-000000000002', 'oil-filter-only',        'Oil Filter Only',            'engine',     12,  10000000,  true,   20),
    ('00000001-0000-4000-8000-000000000003', 'engine-air-filter',      'Engine Air Filter',          'filters',    24,  30000000,  true,   30),
    ('00000001-0000-4000-8000-000000000004', 'cabin-air-filter',       'Cabin Air Filter',           'filters',    12,  15000000,  false,  40),
    ('00000001-0000-4000-8000-000000000005', 'fuel-filter',            'Fuel Filter',                'filters',    48,  60000000,  false,  50),
    ('00000001-0000-4000-8000-000000000006', 'spark-plugs',            'Spark Plugs',                'engine',     60, 100000000,  false,  60),
    ('00000001-0000-4000-8000-000000000007', 'ignition-coils',         'Ignition Coils',             'engine',   NULL, 160000000,  false,  70),
    ('00000001-0000-4000-8000-000000000008', 'timing-belt',            'Timing Belt',                'engine',    120, 150000000,  false,  80),
    ('00000001-0000-4000-8000-000000000009', 'accessory-drive-belt',   'Accessory Drive Belt',       'engine',     60, 100000000,  false,  90),
    ('00000001-0000-4000-8000-00000000000a', 'valve-clearance',        'Valve Clearance Check',      'engine',   NULL, 100000000,  false, 100),
    ('00000001-0000-4000-8000-00000000000b', 'brake-fluid',            'Brake Fluid',                'brakes',     24,      NULL,  true,  110),
    ('00000001-0000-4000-8000-00000000000c', 'brake-pads-front',       'Brake Pads (Front)',         'brakes',   NULL,  40000000,  true,  120),
    ('00000001-0000-4000-8000-00000000000d', 'brake-pads-rear',        'Brake Pads (Rear)',          'brakes',   NULL,  50000000,  true,  130),
    ('00000001-0000-4000-8000-00000000000e', 'brake-rotors-front',     'Brake Rotors (Front)',       'brakes',   NULL,  80000000,  true,  140),
    ('00000001-0000-4000-8000-00000000000f', 'brake-rotors-rear',      'Brake Rotors (Rear)',        'brakes',   NULL, 100000000,  true,  150),
    ('00000001-0000-4000-8000-000000000010', 'clutch-fluid',           'Clutch Fluid',               'drivetrain', 24,      NULL,  false, 160),
    ('00000001-0000-4000-8000-000000000011', 'engine-coolant',         'Engine Coolant',             'cooling',    60, 100000000,  false, 170),
    ('00000001-0000-4000-8000-000000000012', 'transmission-fluid',     'Transmission Fluid',         'drivetrain', 60,  80000000,  true,  180),
    ('00000001-0000-4000-8000-000000000013', 'differential-fluid',     'Differential Fluid',         'drivetrain', 60,  80000000,  true,  190),
    ('00000001-0000-4000-8000-000000000014', 'transfer-case-fluid',    'Transfer Case Fluid',        'drivetrain', 60,  80000000,  true,  200),
    ('00000001-0000-4000-8000-000000000015', 'power-steering-fluid',   'Power Steering Fluid',       'drivetrain', 48,  80000000,  false, 210),
    ('00000001-0000-4000-8000-000000000016', 'tire-rotation',          'Tire Rotation',              'tires',       6,  10000000,  false, 220),
    ('00000001-0000-4000-8000-000000000017', 'tire-replacement',       'Tire Replacement',           'tires',      72,  60000000,  false, 230),
    ('00000001-0000-4000-8000-000000000018', 'wheel-alignment',        'Wheel Alignment',            'suspension', 24,  30000000,  false, 240),
    ('00000001-0000-4000-8000-000000000019', 'battery-replacement',    'Battery Replacement',        'electrical', 48,      NULL,  false, 250),
    ('00000001-0000-4000-8000-00000000001a', 'wiper-blades',           'Wiper Blades',               'body',       12,      NULL,  false, 260),
    ('00000001-0000-4000-8000-00000000001b', 'ac-service',             'A/C Service',                'other',      36,      NULL,  false, 270),
    ('00000001-0000-4000-8000-00000000001c', 'safety-inspection',      'Safety / Emissions Inspection', 'inspection', 12,   NULL,  false, 280),
    ('00000001-0000-4000-8000-00000000001d', 'general-service',        'Other / Custom',             'other',    NULL,      NULL,  false, 999);

-- +goose Down
DROP TABLE service_defs;
