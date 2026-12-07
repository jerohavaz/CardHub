-- +goose Up

-- SeaweedFS filer root configured externally; object keys are relative paths.
-- Nullable keys indicate assets not yet uploaded. Set image_synced_at only
-- after both resolutions are uploaded successfully; retry missing assets independently.

-- One record per TCGdex locale and external ID. Locale is the API path
-- segment, not an assertion about the physical language of a printing.
CREATE TABLE catalog_series (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    locale TEXT NOT NULL,
    tcgdex_id TEXT NOT NULL,
    name TEXT NOT NULL,
    source_logo_url TEXT,
    logo_object_key TEXT,
    logo_synced_at TIMESTAMPTZ,
    source_payload JSONB NOT NULL CHECK (jsonb_typeof(source_payload) = 'object'),
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (locale, tcgdex_id)
);

CREATE TABLE catalog_sets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    locale TEXT NOT NULL,
    tcgdex_id TEXT NOT NULL,
    series_tcgdex_id TEXT NOT NULL,
    name TEXT NOT NULL,
    source_logo_url TEXT,
    logo_object_key TEXT,
    logo_synced_at TIMESTAMPTZ,
    source_symbol_url TEXT,
    symbol_object_key TEXT,
    symbol_synced_at TIMESTAMPTZ,
    tcg_online TEXT,
    release_date DATE,
    card_count_total INTEGER CHECK (card_count_total >= 0),
    card_count_official INTEGER CHECK (card_count_official >= 0),
    card_count_normal INTEGER CHECK (card_count_normal >= 0),
    card_count_reverse INTEGER CHECK (card_count_reverse >= 0),
    card_count_holo INTEGER CHECK (card_count_holo >= 0),
    card_count_first_edition INTEGER CHECK (card_count_first_edition >= 0),
    legal_standard BOOLEAN,
    legal_expanded BOOLEAN,
    boosters JSONB CHECK (jsonb_typeof(boosters) = 'array'),
    source_payload JSONB NOT NULL CHECK (jsonb_typeof(source_payload) = 'object'),
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (locale, tcgdex_id),
    FOREIGN KEY (locale, series_tcgdex_id)
        REFERENCES catalog_series (locale, tcgdex_id)
        ON DELETE RESTRICT
);

CREATE INDEX catalog_sets_series_idx
    ON catalog_sets (locale, series_tcgdex_id);
CREATE INDEX catalog_sets_release_date_idx
    ON catalog_sets (locale, release_date DESC);

CREATE TABLE catalog_cards (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    locale TEXT NOT NULL,
    tcgdex_id TEXT NOT NULL,
    set_tcgdex_id TEXT NOT NULL,
    local_id TEXT NOT NULL, -- Keep leading zeros and alphanumeric collector numbers.
    name TEXT NOT NULL,
    source_image_url TEXT,
    image_low_object_key TEXT,
    image_high_object_key TEXT,
    image_synced_at TIMESTAMPTZ,
    category TEXT NOT NULL,
    illustrator TEXT,
    rarity TEXT,

    -- Pokemon-specific properties. NULL is different from zero or an empty array.
    dex_ids INTEGER[],
    hp INTEGER CHECK (hp >= 0),
    types TEXT[],
    evolve_from TEXT,
    description TEXT,
    level TEXT, -- May be X rather than a number.
    stage TEXT,
    suffix TEXT,
    item JSONB CHECK (jsonb_typeof(item) = 'object'),
    abilities JSONB CHECK (jsonb_typeof(abilities) = 'array'),
    attacks JSONB CHECK (jsonb_typeof(attacks) = 'array'),
    weaknesses JSONB CHECK (jsonb_typeof(weaknesses) = 'array'),
    resistances JSONB CHECK (jsonb_typeof(resistances) = 'array'),
    retreat INTEGER CHECK (retreat >= 0),

    -- Trainer and Energy properties.
    effect TEXT,
    trainer_type TEXT,
    energy_type TEXT,

    regulation_mark TEXT,
    legal_standard BOOLEAN,
    legal_expanded BOOLEAN,

    -- Preserve all flags (normal, reverse, holo, firstEdition, wPromo).
    -- Do not infer combinations or physical printing identities from these.
    variants JSONB NOT NULL CHECK (jsonb_typeof(variants) = 'object'),
    -- Reserved for richer upstream variant information if supplied.
    variants_detailed JSONB,
    -- SQL NULL = unspecified/all boosters in the upstream convention;
    -- [] = no boosters; nonempty array = explicit booster list.
    boosters JSONB CHECK (jsonb_typeof(boosters) = 'array'),

    source_updated_at TIMESTAMPTZ,
    -- Full upstream object except pricing, stored independently below.
    -- Keeps unknown properties and the original nested set brief.
    source_payload JSONB NOT NULL CHECK (jsonb_typeof(source_payload) = 'object'),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (locale, tcgdex_id),
    FOREIGN KEY (locale, set_tcgdex_id)
        REFERENCES catalog_sets (locale, tcgdex_id)
        ON DELETE RESTRICT
);

CREATE INDEX catalog_cards_set_idx
    ON catalog_cards (locale, set_tcgdex_id, local_id);
CREATE INDEX catalog_cards_name_idx
    ON catalog_cards (locale, lower(name));
CREATE INDEX catalog_cards_category_idx
    ON catalog_cards (locale, category);
CREATE INDEX catalog_cards_rarity_idx
    ON catalog_cards (locale, rarity);
CREATE INDEX catalog_cards_dex_ids_idx
    ON catalog_cards USING GIN (dex_ids);
CREATE INDEX catalog_cards_types_idx
    ON catalog_cards USING GIN (types);

-- Append-only marketplace snapshots. Keep provider-specific variants and
-- metrics in their original JSON shape; extract prices as NUMERIC.
-- observed_on is the UTC date of collection, not a historical sale date.
-- When the provider supplies a timestamp, deduplicate by that timestamp.
-- Otherwise keep at most one observation per UTC day.
CREATE TABLE catalog_card_prices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    card_id UUID NOT NULL REFERENCES catalog_cards (id) ON DELETE RESTRICT,
    provider TEXT NOT NULL,
    currency TEXT,
    source_updated_at TIMESTAMPTZ,
    source_payload JSONB NOT NULL CHECK (jsonb_typeof(source_payload) = 'object'),
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    observed_on DATE GENERATED ALWAYS AS
        ((fetched_at AT TIME ZONE 'UTC')::DATE) STORED
);

CREATE UNIQUE INDEX catalog_card_prices_source_unique_idx
    ON catalog_card_prices (card_id, provider, source_updated_at)
    WHERE source_updated_at IS NOT NULL;

CREATE UNIQUE INDEX catalog_card_prices_observation_unique_idx
    ON catalog_card_prices (card_id, provider, observed_on)
    WHERE source_updated_at IS NULL;

CREATE INDEX catalog_card_prices_history_idx
    ON catalog_card_prices (
        card_id, provider,
        (COALESCE(source_updated_at, fetched_at)) DESC,
        fetched_at DESC, id DESC
    );

CREATE VIEW catalog_card_latest_prices AS
SELECT DISTINCT ON (card_id, provider) *
FROM catalog_card_prices
ORDER BY card_id, provider,
    COALESCE(source_updated_at, fetched_at) DESC,
    fetched_at DESC, id DESC;

-- Write completed_at only after the full locale metadata import succeeds.
-- Asset downloads are independently retryable and do not block metadata bootstrap.
-- Upsert by locale + tcgdex_id, never replace existing UUIDs.
-- The bootstrap command must take an advisory lock and retry partial imports.
CREATE TABLE catalog_bootstrap_state (
    locale TEXT PRIMARY KEY,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    CHECK (completed_at IS NULL OR completed_at >= started_at)
);

-- +goose Down

DROP TABLE catalog_bootstrap_state;
DROP VIEW catalog_card_latest_prices;
DROP TABLE catalog_card_prices;
DROP TABLE catalog_cards;
DROP TABLE catalog_sets;
DROP TABLE catalog_series;
