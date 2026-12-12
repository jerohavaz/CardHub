-- +goose Up

-- ============================================================
-- Inventory Entries
-- ============================================================

-- Stores the cards owned by each user.
-- Equal cards (same catalog card and variant) are merged into one
-- entry with a quantity. Entries always hold at least one card.
CREATE TABLE inventory_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id UUID NOT NULL
        REFERENCES users (id) ON DELETE CASCADE,

    -- The catalog card already determines the language (locale).
    card_id UUID NOT NULL
        REFERENCES catalog_cards (id) ON DELETE RESTRICT,

    -- Matches the variant flags retained by the catalog importer.
    variant TEXT NOT NULL DEFAULT 'normal'
        CHECK (variant IN ('normal', 'reverse', 'holo', 'firstEdition', 'wPromo')),

    quantity INTEGER NOT NULL
        CHECK (quantity BETWEEN 1 AND 9999),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (user_id, card_id, variant)
);

-- User lookups are covered by the unique constraint's leading column.
-- Supports the catalog card foreign key.
CREATE INDEX inventory_entries_card_id_idx
    ON inventory_entries (card_id);


-- +goose Down

DROP TABLE inventory_entries;
