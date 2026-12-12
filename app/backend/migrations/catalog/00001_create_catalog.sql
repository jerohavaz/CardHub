-- +goose Up

-- ============================================================
-- Catalog Series
-- ============================================================

-- Stores localized series metadata.
-- The internal UUID remains stable across imports.
CREATE TABLE catalog_series (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    locale TEXT NOT NULL,
    tcgdex_id TEXT NOT NULL,

    name TEXT NOT NULL,

    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (locale, tcgdex_id)
);


-- ============================================================
-- Catalog Sets
-- ============================================================

-- Stores localized set metadata and its parent series.
-- Logo object keys reference the downloaded assets in SeaweedFS.
CREATE TABLE catalog_sets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    locale TEXT NOT NULL,
    tcgdex_id TEXT NOT NULL,
    series_tcgdex_id TEXT NOT NULL,

    name TEXT NOT NULL,

    source_logo_url TEXT,
    logo_object_key TEXT,
    logo_synced_at TIMESTAMPTZ,

    release_date DATE,

    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (locale, tcgdex_id),

    FOREIGN KEY (locale, series_tcgdex_id)
        REFERENCES catalog_series (locale, tcgdex_id)
        ON DELETE RESTRICT
);

-- Supports lookups of sets belonging to a localized series.
CREATE INDEX catalog_sets_series_idx
    ON catalog_sets (locale, series_tcgdex_id);

-- Supports release-date ordering within a locale.
CREATE INDEX catalog_sets_release_date_idx
    ON catalog_sets (locale, release_date DESC);


-- ============================================================
-- Catalog Cards
-- ============================================================

-- Stores only the card metadata required by the application.
-- Cards reference sets in the same locale.
CREATE TABLE catalog_cards (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    locale TEXT NOT NULL,
    tcgdex_id TEXT NOT NULL,
    set_tcgdex_id TEXT NOT NULL,

    -- Collector numbers retain leading zeros and suffixes.
    local_id TEXT NOT NULL,
    name TEXT NOT NULL,

    -- Source artwork URL and stored SeaweedFS object references.
    source_image_url TEXT,
    image_low_object_key TEXT,
    image_high_object_key TEXT,
    image_synced_at TIMESTAMPTZ,

    category TEXT NOT NULL,
    rarity TEXT,
    hp INTEGER CHECK (hp >= 0),
    types TEXT[],
    description TEXT,

    -- The importer retains only name and effect, plus attack damage.
    abilities JSONB CHECK (jsonb_typeof(abilities) = 'array'),
    attacks JSONB CHECK (jsonb_typeof(attacks) = 'array'),
    effect TEXT,

    -- The importer retains normal, reverse, holo, firstEdition
    -- and wPromo variant flags.
    variants JSONB NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(variants) = 'object'),

    source_updated_at TIMESTAMPTZ,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,

    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (locale, tcgdex_id),

    FOREIGN KEY (locale, set_tcgdex_id)
        REFERENCES catalog_sets (locale, tcgdex_id)
        ON DELETE RESTRICT
);

-- Supports set filtering and collector-number lookups within a set.
CREATE INDEX catalog_cards_set_idx
    ON catalog_cards (
        locale,
        set_tcgdex_id,
        local_id
    );

-- Supports case-insensitive name ordering.
CREATE INDEX catalog_cards_name_idx
    ON catalog_cards (locale, lower(name));

-- Supports rarity filtering within a locale.
CREATE INDEX catalog_cards_rarity_idx
    ON catalog_cards (locale, rarity);

-- Supports containment queries against the card's type array.
CREATE INDEX catalog_cards_types_idx
    ON catalog_cards USING GIN (types);


-- ============================================================
-- Cardmarket Price History
-- ============================================================

-- Stores append-only Cardmarket price observations in EUR.
-- The importer selects a consistent normal or holo price pair.
CREATE TABLE catalog_card_prices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    card_id UUID NOT NULL
        REFERENCES catalog_cards (id)
        ON DELETE RESTRICT,

    trend NUMERIC CHECK (trend >= 0),
    avg30 NUMERIC CHECK (avg30 >= 0),
    is_holo BOOLEAN NOT NULL DEFAULT FALSE,

    source_updated_at TIMESTAMPTZ,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- UTC observation date used when the upstream timestamp is absent.
    observed_on DATE GENERATED ALWAYS AS (
        (fetched_at AT TIME ZONE 'UTC')::DATE
    ) STORED,

    CHECK (
        trend IS NOT NULL
        OR avg30 IS NOT NULL
    )
);

-- Prevents repeated imports of the same upstream price observation.
CREATE UNIQUE INDEX catalog_card_prices_source_unique_idx
    ON catalog_card_prices (card_id, source_updated_at)
    WHERE source_updated_at IS NOT NULL;

-- Allows at most one observation per UTC day without a source timestamp.
CREATE UNIQUE INDEX catalog_card_prices_observation_unique_idx
    ON catalog_card_prices (card_id, observed_on)
    WHERE source_updated_at IS NULL;

-- Supports both latest-price lookups and historical price retrieval.
CREATE INDEX catalog_card_prices_history_idx
    ON catalog_card_prices (
        card_id,
        (COALESCE(source_updated_at, fetched_at)) DESC,
        fetched_at DESC,
        id DESC
    );


-- ============================================================
-- Catalog Read Projections
-- ============================================================

-- Builds the set projection with its series metadata.
-- JSON is assembled on read rather than stored as a duplicate payload.
CREATE VIEW catalog_set_details AS
SELECT
    s.id,
    s.locale,
    s.tcgdex_id,
    s.name,
    s.release_date,
    s.logo_object_key,
    jsonb_build_object(
        'id', s.tcgdex_id,
        'uuid', s.id,
        'name', s.name,
        'releaseDate', s.release_date,
        'logo', s.logo_object_key,
        'serie', jsonb_build_object(
            'id', r.tcgdex_id,
            'name', r.name
        )
    ) AS data
FROM catalog_sets s
JOIN catalog_series r
    ON r.locale = s.locale
   AND r.tcgdex_id = s.series_tcgdex_id;

-- Builds the card projection used for retrieval and search.
-- Includes localized set metadata, stored image references and the
-- latest available price observation. Cards without prices remain visible.
CREATE VIEW catalog_card_details AS
SELECT
    c.id,
    c.locale,
    c.tcgdex_id,
    c.local_id,
    c.name,
    c.set_tcgdex_id,
    c.rarity,
    c.types,
    s.name AS set_name,
    s.release_date,
    p.trend,
    jsonb_build_object(
        'id', c.id,
        'locale', c.locale,
        'data', jsonb_strip_nulls(
            jsonb_build_object(
                'id', c.tcgdex_id,
                'localId', c.local_id,
                'name', c.name,
                'image', c.source_image_url,
                'category', c.category,
                'rarity', c.rarity,
                'set', s.data,
                'types', c.types,
                'hp', c.hp,
                'description', c.description,
                'attacks', c.attacks,
                'abilities', c.abilities,
                'effect', c.effect,
                'variants', c.variants,
                'updated', c.source_updated_at
            )
        ),
        'imageLow', c.image_low_object_key,
        'imageHigh', c.image_high_object_key,
        'pricing', CASE
            WHEN p.id IS NULL THEN '{}'::jsonb
            ELSE jsonb_build_object(
                'cardmarket', jsonb_build_object(
                    'trend', p.trend,
                    'avg30', p.avg30,
                    'isHolo', p.is_holo,
                    'updated', p.source_updated_at
                )
            )
        END
    ) AS card
FROM catalog_cards c
JOIN catalog_set_details s
    ON s.locale = c.locale
   AND s.tcgdex_id = c.set_tcgdex_id
LEFT JOIN LATERAL (
    SELECT
        id,
        trend,
        avg30,
        is_holo,
        source_updated_at
    FROM catalog_card_prices
    WHERE card_id = c.id
    ORDER BY
        COALESCE(source_updated_at, fetched_at) DESC,
        fetched_at DESC,
        id DESC
    LIMIT 1
) p ON TRUE
WHERE c.is_active;


-- ============================================================
-- Catalog Synchronization State
-- ============================================================

-- Tracks initial bootstrap and recurring metadata synchronization
-- independently for each locale.
-- Successful completion timestamps survive backend restarts.
CREATE TABLE catalog_bootstrap_state (
    locale TEXT PRIMARY KEY,

    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,

    last_sync_started_at TIMESTAMPTZ,
    last_sync_completed_at TIMESTAMPTZ,

    CHECK (
        completed_at IS NULL
        OR completed_at >= started_at
    )
);


-- +goose Down

-- Remove views and dependent tables in reverse dependency order.
DROP TABLE catalog_bootstrap_state;
DROP VIEW catalog_card_details;
DROP VIEW catalog_set_details;
DROP TABLE catalog_card_prices;
DROP TABLE catalog_cards;
DROP TABLE catalog_sets;
DROP TABLE catalog_series;