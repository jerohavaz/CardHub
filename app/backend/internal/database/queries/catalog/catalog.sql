-- ============================================================
-- Catalog Metadata Import
-- ============================================================

-- name: UpsertCatalogSeries :exec
-- Imports localized series metadata while preserving its internal UUID.
INSERT INTO catalog_series (
    locale,
    tcgdex_id,
    name
)
SELECT
    sqlc.arg(locale)::text,
    j->>'id',
    j->>'name'
FROM (
    SELECT sqlc.arg(payload)::jsonb AS j
) x
WHERE TRUE
ON CONFLICT (locale, tcgdex_id) DO UPDATE
SET
    name = excluded.name,
    fetched_at = NOW(),
    updated_at = NOW();

-- name: UpsertCatalogSet :exec
-- Imports localized set metadata and its series relationship.
-- Invalidates the stored logo reference when the source URL changes.
INSERT INTO catalog_sets (
    locale,
    tcgdex_id,
    series_tcgdex_id,
    name,
    source_logo_url,
    release_date
)
SELECT
    sqlc.arg(locale)::text,
    j->>'id',
    j#>>'{serie,id}',
    j->>'name',
    NULLIF(j->>'logo', ''),
    NULLIF(j->>'releaseDate', '')::date
FROM (
    SELECT sqlc.arg(payload)::jsonb AS j
) x
WHERE TRUE
ON CONFLICT (locale, tcgdex_id) DO UPDATE
SET
    series_tcgdex_id = excluded.series_tcgdex_id,
    name = excluded.name,
    logo_object_key = CASE
        WHEN catalog_sets.source_logo_url IS DISTINCT FROM excluded.source_logo_url
        THEN NULL
        ELSE catalog_sets.logo_object_key
    END,
    logo_synced_at = CASE
        WHEN catalog_sets.source_logo_url IS DISTINCT FROM excluded.source_logo_url
        THEN NULL
        ELSE catalog_sets.logo_synced_at
    END,
    source_logo_url = excluded.source_logo_url,
    release_date = excluded.release_date,
    fetched_at = NOW(),
    updated_at = NOW();

-- name: UpsertCatalogCard :one
-- Imports the selected card fields and returns the stable internal UUID.
-- Whitelists nested attack, ability and variant fields rather than storing
-- the complete upstream payload.
--
-- A changed image URL invalidates the stored image references. A temporarily
-- missing URL must not erase an existing image.
INSERT INTO catalog_cards (
    locale,
    tcgdex_id,
    set_tcgdex_id,
    local_id,
    name,
    source_image_url,
    category,
    rarity,
    hp,
    types,
    description,
    abilities,
    attacks,
    effect,
    variants,
    source_updated_at
)
SELECT
    sqlc.arg(locale)::text,
    j->>'id',
    j#>>'{set,id}',
    j->>'localId',
    j->>'name',
    NULLIF(j->>'image', ''),
    j->>'category',
    j->>'rarity',
    (j->>'hp')::int,
    CASE
        WHEN jsonb_typeof(j->'types') = 'array'
        THEN ARRAY(
            SELECT jsonb_array_elements_text(j->'types')
        )
    END,
    j->>'description',
    CASE
        WHEN jsonb_typeof(j->'abilities') = 'array'
        THEN COALESCE(
            (
                SELECT jsonb_agg(
                    jsonb_strip_nulls(
                        jsonb_build_object(
                            'name', a.value->'name',
                            'effect', a.value->'effect'
                        )
                    ) ORDER BY a.ord
                )
                FROM jsonb_array_elements(j->'abilities')
                    WITH ORDINALITY AS a(value, ord)
            ),
            '[]'::jsonb
        )
    END,
    CASE
        WHEN jsonb_typeof(j->'attacks') = 'array'
        THEN COALESCE(
            (
                SELECT jsonb_agg(
                    jsonb_strip_nulls(
                        jsonb_build_object(
                            'name', a.value->'name',
                            'damage', a.value->'damage',
                            'effect', a.value->'effect'
                        )
                    ) ORDER BY a.ord
                )
                FROM jsonb_array_elements(j->'attacks')
                    WITH ORDINALITY AS a(value, ord)
            ),
            '[]'::jsonb
        )
    END,
    j->>'effect',
    jsonb_strip_nulls(
        jsonb_build_object(
            'normal', j#>'{variants,normal}',
            'reverse', j#>'{variants,reverse}',
            'holo', j#>'{variants,holo}',
            'firstEdition', j#>'{variants,firstEdition}',
            'wPromo', j#>'{variants,wPromo}'
        )
    ),
    NULLIF(j->>'updated', '')::timestamptz
FROM (
    SELECT sqlc.arg(payload)::jsonb AS j
) x
WHERE TRUE
ON CONFLICT (locale, tcgdex_id) DO UPDATE
SET
    set_tcgdex_id = excluded.set_tcgdex_id,
    local_id = excluded.local_id,
    name = excluded.name,
    image_low_object_key = CASE
        WHEN excluded.source_image_url IS NOT NULL
          AND catalog_cards.source_image_url IS DISTINCT FROM excluded.source_image_url
        THEN NULL
        ELSE catalog_cards.image_low_object_key
    END,
    image_high_object_key = CASE
        WHEN excluded.source_image_url IS NOT NULL
          AND catalog_cards.source_image_url IS DISTINCT FROM excluded.source_image_url
        THEN NULL
        ELSE catalog_cards.image_high_object_key
    END,
    image_synced_at = CASE
        WHEN excluded.source_image_url IS NOT NULL
          AND catalog_cards.source_image_url IS DISTINCT FROM excluded.source_image_url
        THEN NULL
        ELSE catalog_cards.image_synced_at
    END,
    source_image_url = COALESCE(excluded.source_image_url, catalog_cards.source_image_url),
    category = excluded.category,
    rarity = excluded.rarity,
    hp = excluded.hp,
    types = excluded.types,
    description = excluded.description,
    abilities = excluded.abilities,
    attacks = excluded.attacks,
    effect = excluded.effect,
    variants = excluded.variants,
    source_updated_at = excluded.source_updated_at,
    is_active = TRUE,
    fetched_at = NOW(),
    updated_at = NOW()
RETURNING id;


-- ============================================================
-- Card Retrieval and Search
-- ============================================================

-- name: GetCatalogCard :one
-- Retrieves an active card with its set, series and latest stored price.
SELECT card::jsonb
FROM catalog_card_details
WHERE id = sqlc.arg(id)::uuid;

-- name: SearchCatalogCards :many
-- Searches localized card and set names by substring, or matches card IDs
-- and collector numbers exactly. Empty filter values disable those filters.
--
-- Supports release-date and price sorting, with missing values last.
-- The name and UUID provide a deterministic order for pagination.
SELECT card::jsonb
FROM catalog_card_details
WHERE locale = sqlc.arg(locale)::text
  AND (
      sqlc.arg(search)::text = ''
      OR strpos(lower(name), lower(sqlc.arg(search)::text)) > 0
      OR strpos(lower(set_name), lower(sqlc.arg(search)::text)) > 0
      OR tcgdex_id = sqlc.arg(search)::text
      OR local_id = sqlc.arg(search)::text
  )
  AND (
      sqlc.arg(set_id)::text = ''
      OR set_tcgdex_id = sqlc.arg(set_id)::text
  )
  AND (
      sqlc.arg(card_type)::text = ''
      OR types @> ARRAY[sqlc.arg(card_type)::text]
  )
  AND (
      sqlc.arg(rarity)::text = ''
      OR rarity = sqlc.arg(rarity)::text
  )
ORDER BY
    CASE WHEN sqlc.arg(sort)::text = 'newest' THEN release_date END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort)::text = 'price_asc' THEN trend END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort)::text = 'price_desc' THEN trend END DESC NULLS LAST,
    lower(name),
    id
LIMIT sqlc.arg(page_limit)::integer
OFFSET sqlc.arg(page_offset)::integer;

-- name: GetCatalogFilters :one
-- Derives localized filter options from the stored catalog.
-- Returns empty arrays when no options exist and orders sets newest first.
SELECT jsonb_build_object(
    'types', COALESCE(
        (
            SELECT jsonb_agg(t ORDER BY t)
            FROM (
                SELECT DISTINCT unnest(types) AS t
                FROM catalog_cards
                WHERE locale = sqlc.arg(locale)::text
                  AND is_active
            ) options
        ),
        '[]'::jsonb
    ),
    'rarities', COALESCE(
        (
            SELECT jsonb_agg(rarity ORDER BY rarity)
            FROM (
                SELECT DISTINCT rarity
                FROM catalog_cards
                WHERE locale = sqlc.arg(locale)::text
                  AND is_active
                  AND rarity IS NOT NULL
            ) options
        ),
        '[]'::jsonb
    ),
    'sets', COALESCE(
        (
            SELECT jsonb_agg(data ORDER BY release_date DESC NULLS LAST, name, id)
            FROM catalog_set_details
            WHERE locale = sqlc.arg(locale)::text
        ),
        '[]'::jsonb
    )
)::jsonb AS filters;


-- ============================================================
-- Price History
-- ============================================================

-- name: InsertCatalogPriceSnapshots :exec
-- Appends a Cardmarket EUR price snapshot when usable metrics exist.
-- Prefers normal trend, then holo trend; when neither exists, prefers
-- normal avg30 over holo avg30. Both metrics use the same variant.
--
-- Conflicts are ignored so repeated imports do not duplicate snapshots.
INSERT INTO catalog_card_prices (
    card_id,
    trend,
    avg30,
    is_holo,
    source_updated_at
)
SELECT
    sqlc.arg(card_id)::uuid,
    CASE WHEN use_holo THEN holo_trend ELSE normal_trend END,
    CASE WHEN use_holo THEN holo_avg30 ELSE normal_avg30 END,
    use_holo,
    source_updated_at
FROM (
    SELECT
        *,
        normal_trend IS NULL AND (
            holo_trend IS NOT NULL
            OR (normal_avg30 IS NULL AND holo_avg30 IS NOT NULL)
        ) AS use_holo
    FROM (
        SELECT
            CASE
                WHEN jsonb_typeof(p->'trend') = 'number'
                THEN (p->>'trend')::numeric
            END AS normal_trend,
            CASE
                WHEN jsonb_typeof(p->'avg30') = 'number'
                THEN (p->>'avg30')::numeric
            END AS normal_avg30,
            CASE
                WHEN jsonb_typeof(p->'trend-holo') = 'number'
                THEN (p->>'trend-holo')::numeric
            END AS holo_trend,
            CASE
                WHEN jsonb_typeof(p->'avg30-holo') = 'number'
                THEN (p->>'avg30-holo')::numeric
            END AS holo_avg30,
            NULLIF(p->>'updated', '')::timestamptz AS source_updated_at
        FROM (
            SELECT sqlc.arg(payload)::jsonb#>'{pricing,cardmarket}' AS p
        ) x
        WHERE jsonb_typeof(p) = 'object'
          AND (p->>'unit' IS NULL OR p->>'unit' = 'EUR')
    ) metrics
) selected
WHERE normal_trend IS NOT NULL
   OR normal_avg30 IS NOT NULL
   OR holo_trend IS NOT NULL
   OR holo_avg30 IS NOT NULL
ON CONFLICT DO NOTHING;

-- name: GetCatalogCardPriceHistory :many
-- Returns stored EUR Cardmarket snapshots from newest to oldest.
-- Uses the fetch timestamp when the upstream update time is missing.
SELECT jsonb_build_object(
    'provider', 'cardmarket',
    'currency', 'EUR',
    'sourceUpdatedAt', source_updated_at,
    'fetchedAt', fetched_at,
    'pricing', jsonb_build_object(
        'trend', trend,
        'avg30', avg30,
        'isHolo', is_holo,
        'updated', source_updated_at
    )
)::jsonb AS snapshot
FROM catalog_card_prices
WHERE card_id = sqlc.arg(card_id)::uuid
  AND sqlc.arg(provider)::text = 'cardmarket'
ORDER BY
    COALESCE(source_updated_at, fetched_at) DESC,
    fetched_at DESC,
    id DESC
LIMIT sqlc.arg(page_limit)::integer
OFFSET sqlc.arg(page_offset)::integer;


-- ============================================================
-- Synchronization State
-- ============================================================

-- name: CatalogBootstrapComplete :one
-- Checks whether the locale has completed its initial metadata import.
SELECT EXISTS (
    SELECT 1
    FROM catalog_bootstrap_state
    WHERE locale = sqlc.arg(locale)::text
      AND completed_at IS NOT NULL
)::boolean AS complete;

-- name: StartCatalogSync :exec
-- Records the start of a synchronization attempt without replacing
-- the timestamp of the last successfully completed synchronization.
INSERT INTO catalog_bootstrap_state (
    locale,
    last_sync_started_at
)
VALUES (
    sqlc.arg(locale)::text,
    NOW()
)
ON CONFLICT (locale) DO UPDATE
SET last_sync_started_at = NOW();

-- name: CompleteCatalogSync :exec
-- Records successful metadata synchronization and preserves
-- the original bootstrap completion timestamp.
UPDATE catalog_bootstrap_state
SET
    completed_at = COALESCE(completed_at, NOW()),
    last_sync_completed_at = NOW()
WHERE locale = sqlc.arg(locale)::text;

-- name: CatalogSyncCompleteSince :one
-- Checks whether a successful synchronization satisfies the scheduled slot.
SELECT EXISTS (
    SELECT 1
    FROM catalog_bootstrap_state
    WHERE locale = sqlc.arg(locale)::text
      AND last_sync_completed_at >= sqlc.arg(scheduled_at)::timestamptz
)::boolean AS complete;


-- ============================================================
-- Asset Retrieval and Synchronization
-- ============================================================

-- name: GetCatalogSetLogo :one
-- Retrieves the stored logo object key for a set.
-- An empty string indicates that no logo is available.
SELECT COALESCE(logo_object_key, '')::text AS object_key
FROM catalog_sets
WHERE id = sqlc.arg(id)::uuid;

-- name: ListPendingCatalogAssets :many
-- Lists set logos and both card image qualities that still require download.
-- Previously stored assets and records without source URLs are excluded.
SELECT jsonb_build_object(
    'id', id,
    'source', source_logo_url,
    'kind', 'sets/logo',
    'suffix', '.webp'
)::jsonb AS asset
FROM catalog_sets
WHERE locale = sqlc.arg(locale)::text
  AND source_logo_url IS NOT NULL
  AND logo_object_key IS NULL

UNION ALL

SELECT jsonb_build_object(
    'id', id,
    'source', source_image_url,
    'kind', 'cards/low',
    'suffix', '/low.webp'
)::jsonb AS asset
FROM catalog_cards
WHERE locale = sqlc.arg(locale)::text
  AND source_image_url IS NOT NULL
  AND image_low_object_key IS NULL

UNION ALL

SELECT jsonb_build_object(
    'id', id,
    'source', source_image_url,
    'kind', 'cards/high',
    'suffix', '/high.webp'
)::jsonb AS asset
FROM catalog_cards
WHERE locale = sqlc.arg(locale)::text
  AND source_image_url IS NOT NULL
  AND image_high_object_key IS NULL;

-- name: SetCatalogSetLogo :exec
-- Records the downloaded logo only if its source URL still matches,
-- preventing an outdated download from overwriting a newer reference.
UPDATE catalog_sets
SET
    logo_object_key = sqlc.arg(object_key)::text,
    logo_synced_at = NOW()
WHERE id = sqlc.arg(id)::uuid
  AND source_logo_url = sqlc.arg(source_url)::text;

-- name: SetCatalogCardLow :exec
-- Records the low-resolution image if its source URL still matches.
UPDATE catalog_cards
SET image_low_object_key = sqlc.arg(object_key)::text
WHERE id = sqlc.arg(id)::uuid
  AND source_image_url = sqlc.arg(source_url)::text;

-- name: SetCatalogCardHigh :exec
-- Records the high-resolution image if its source URL still matches.
UPDATE catalog_cards
SET image_high_object_key = sqlc.arg(object_key)::text
WHERE id = sqlc.arg(id)::uuid
  AND source_image_url = sqlc.arg(source_url)::text;

-- name: CompleteCatalogCardImages :exec
-- Marks image synchronization complete only when both qualities exist.
UPDATE catalog_cards
SET image_synced_at = NOW()
WHERE locale = sqlc.arg(locale)::text
  AND image_synced_at IS NULL
  AND image_low_object_key IS NOT NULL
  AND image_high_object_key IS NOT NULL;


-- ============================================================
-- Synchronization Locking
-- ============================================================

-- name: TryCatalogLock :one
-- Attempts to acquire the session-level catalog synchronization lock.
-- Prevents simultaneous scheduled, manual and bootstrap imports.
SELECT pg_try_advisory_lock(68390421)::boolean AS locked;

-- name: ReleaseCatalogLock :one
-- Releases the synchronization lock on the same database connection.
SELECT pg_advisory_unlock(68390421)::boolean AS unlocked;