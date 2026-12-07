-- name: UpsertCatalogSeries :exec
INSERT INTO catalog_series(locale,tcgdex_id,name,source_logo_url,source_payload)
 SELECT sqlc.arg(locale)::text,j->>'id',j->>'name',j->>'logo',j FROM (SELECT sqlc.arg(payload)::jsonb j) x
 WHERE TRUE
 ON CONFLICT(locale,tcgdex_id) DO UPDATE SET name=excluded.name,source_logo_url=excluded.source_logo_url,
 logo_object_key=CASE WHEN catalog_series.source_logo_url IS DISTINCT FROM excluded.source_logo_url THEN NULL ELSE catalog_series.logo_object_key END,
 logo_synced_at=CASE WHEN catalog_series.source_logo_url IS DISTINCT FROM excluded.source_logo_url THEN NULL ELSE catalog_series.logo_synced_at END,
 source_payload=excluded.source_payload,fetched_at=now(),updated_at=now();

-- name: UpsertCatalogSet :exec
INSERT INTO catalog_sets(locale,tcgdex_id,series_tcgdex_id,name,source_logo_url,source_symbol_url,tcg_online,release_date,card_count_total,card_count_official,card_count_normal,card_count_reverse,card_count_holo,card_count_first_edition,legal_standard,legal_expanded,boosters,source_payload)
 SELECT sqlc.arg(locale)::text,j->>'id',j#>>'{serie,id}',j->>'name',j->>'logo',j->>'symbol',j->>'tcgOnline',NULLIF(j->>'releaseDate','')::date,
 (j#>>'{cardCount,total}')::int,(j#>>'{cardCount,official}')::int,(j#>>'{cardCount,normal}')::int,(j#>>'{cardCount,reverse}')::int,(j#>>'{cardCount,holo}')::int,(j#>>'{cardCount,firstEd}')::int,
 (j#>>'{legal,standard}')::bool,(j#>>'{legal,expanded}')::bool,NULLIF(j->'boosters','null'::jsonb),j FROM (SELECT sqlc.arg(payload)::jsonb j) x
 WHERE TRUE
 ON CONFLICT(locale,tcgdex_id) DO UPDATE SET series_tcgdex_id=excluded.series_tcgdex_id,name=excluded.name,
 logo_object_key=CASE WHEN catalog_sets.source_logo_url IS DISTINCT FROM excluded.source_logo_url THEN NULL ELSE catalog_sets.logo_object_key END,
 symbol_object_key=CASE WHEN catalog_sets.source_symbol_url IS DISTINCT FROM excluded.source_symbol_url THEN NULL ELSE catalog_sets.symbol_object_key END,
 logo_synced_at=CASE WHEN catalog_sets.source_logo_url IS DISTINCT FROM excluded.source_logo_url THEN NULL ELSE catalog_sets.logo_synced_at END,
 symbol_synced_at=CASE WHEN catalog_sets.source_symbol_url IS DISTINCT FROM excluded.source_symbol_url THEN NULL ELSE catalog_sets.symbol_synced_at END,
 source_logo_url=excluded.source_logo_url,source_symbol_url=excluded.source_symbol_url,tcg_online=excluded.tcg_online,release_date=excluded.release_date,card_count_total=excluded.card_count_total,card_count_official=excluded.card_count_official,card_count_normal=excluded.card_count_normal,card_count_reverse=excluded.card_count_reverse,card_count_holo=excluded.card_count_holo,card_count_first_edition=excluded.card_count_first_edition,legal_standard=excluded.legal_standard,legal_expanded=excluded.legal_expanded,boosters=excluded.boosters,source_payload=excluded.source_payload,fetched_at=now(),updated_at=now();

-- name: UpsertCatalogCard :one
INSERT INTO catalog_cards(locale,tcgdex_id,set_tcgdex_id,local_id,name,source_image_url,category,illustrator,rarity,dex_ids,hp,types,evolve_from,description,level,stage,suffix,item,abilities,attacks,weaknesses,resistances,retreat,effect,trainer_type,energy_type,regulation_mark,legal_standard,legal_expanded,variants,variants_detailed,boosters,source_updated_at,source_payload)
 SELECT sqlc.arg(locale)::text,j->>'id',j#>>'{set,id}',j->>'localId',j->>'name',j->>'image',j->>'category',j->>'illustrator',j->>'rarity',
 CASE WHEN jsonb_typeof(j->'dexId')='array' THEN ARRAY(SELECT jsonb_array_elements_text(j->'dexId')::int) END,
 (j->>'hp')::int,CASE WHEN jsonb_typeof(j->'types')='array' THEN ARRAY(SELECT jsonb_array_elements_text(j->'types')) END,
 j->>'evolveFrom',j->>'description',j->>'level',j->>'stage',j->>'suffix',NULLIF(j->'item','null'),NULLIF(j->'abilities','null'),NULLIF(j->'attacks','null'),NULLIF(j->'weaknesses','null'),NULLIF(j->'resistances','null'),(j->>'retreat')::int,j->>'effect',j->>'trainerType',j->>'energyType',j->>'regulationMark',(j#>>'{legal,standard}')::bool,(j#>>'{legal,expanded}')::bool,COALESCE(NULLIF(j->'variants','null'),'{}'),NULLIF(j->'variants_detailed','null'),NULLIF(j->'boosters','null'),NULLIF(j->>'updated','')::timestamptz,j-'pricing'
 FROM (SELECT sqlc.arg(payload)::jsonb j) x
 WHERE TRUE
 ON CONFLICT(locale,tcgdex_id) DO UPDATE SET set_tcgdex_id=excluded.set_tcgdex_id,local_id=excluded.local_id,name=excluded.name,
 image_low_object_key=CASE WHEN catalog_cards.source_image_url IS DISTINCT FROM excluded.source_image_url THEN NULL ELSE catalog_cards.image_low_object_key END,
 image_high_object_key=CASE WHEN catalog_cards.source_image_url IS DISTINCT FROM excluded.source_image_url THEN NULL ELSE catalog_cards.image_high_object_key END,
 image_synced_at=CASE WHEN catalog_cards.source_image_url IS DISTINCT FROM excluded.source_image_url THEN NULL ELSE catalog_cards.image_synced_at END,
 source_image_url=excluded.source_image_url,category=excluded.category,illustrator=excluded.illustrator,rarity=excluded.rarity,dex_ids=excluded.dex_ids,hp=excluded.hp,types=excluded.types,evolve_from=excluded.evolve_from,description=excluded.description,level=excluded.level,stage=excluded.stage,suffix=excluded.suffix,item=excluded.item,abilities=excluded.abilities,attacks=excluded.attacks,weaknesses=excluded.weaknesses,resistances=excluded.resistances,retreat=excluded.retreat,effect=excluded.effect,trainer_type=excluded.trainer_type,energy_type=excluded.energy_type,regulation_mark=excluded.regulation_mark,legal_standard=excluded.legal_standard,legal_expanded=excluded.legal_expanded,variants=excluded.variants,variants_detailed=excluded.variants_detailed,boosters=excluded.boosters,source_updated_at=excluded.source_updated_at,source_payload=excluded.source_payload,is_active=true,fetched_at=now(),updated_at=now()
 RETURNING id;

-- name: InsertCatalogPriceSnapshots :exec
INSERT INTO catalog_card_prices(card_id,provider,currency,source_updated_at,source_payload)
 SELECT sqlc.arg(card_id)::uuid,key,value->>'unit',CASE WHEN jsonb_typeof(value->'updated')='string' THEN NULLIF(value->>'updated','')::timestamptz END,value
 FROM jsonb_each(CASE WHEN jsonb_typeof(sqlc.arg(payload)::jsonb->'pricing')='object' THEN sqlc.arg(payload)::jsonb->'pricing' ELSE '{}'::jsonb END)
 WHERE jsonb_typeof(value)='object' ON CONFLICT DO NOTHING;

-- name: GetCatalogCard :one
SELECT jsonb_build_object(
    'id', c.id,
    'locale', c.locale,
    'data', c.source_payload,
    'imageLow', c.image_low_object_key,
    'imageHigh', c.image_high_object_key,
    'pricing', COALESCE((
        SELECT jsonb_object_agg(p.provider, p.source_payload)
        FROM catalog_card_latest_prices p WHERE p.card_id = c.id
    ), '{}'::jsonb)
)::jsonb AS card
FROM catalog_cards c
WHERE c.id = sqlc.arg(id)::uuid AND c.is_active;

-- name: SearchCatalogCards :many
SELECT jsonb_build_object(
    'id', c.id,
    'locale', c.locale,
    'data', c.source_payload,
    'imageLow', c.image_low_object_key,
    'imageHigh', c.image_high_object_key,
    'pricing', COALESCE((
        SELECT jsonb_object_agg(p.provider, p.source_payload)
        FROM catalog_card_latest_prices p WHERE p.card_id = c.id
    ), '{}'::jsonb)
)::jsonb AS card
FROM catalog_cards c
WHERE c.locale = sqlc.arg(locale)::text AND c.is_active
  AND (sqlc.arg(search)::text = '' OR strpos(lower(c.name), lower(sqlc.arg(search)::text)) > 0
       OR c.tcgdex_id = sqlc.arg(search)::text OR c.local_id = sqlc.arg(search)::text)
ORDER BY lower(c.name), c.id
LIMIT sqlc.arg(page_limit)::integer OFFSET sqlc.arg(page_offset)::integer;

-- name: GetCatalogCardPriceHistory :many
SELECT jsonb_build_object(
    'provider', provider, 'currency', currency,
    'sourceUpdatedAt', source_updated_at, 'fetchedAt', fetched_at,
    'pricing', source_payload
)::jsonb AS snapshot
FROM catalog_card_prices
WHERE card_id = sqlc.arg(card_id)::uuid AND provider = sqlc.arg(provider)::text
ORDER BY COALESCE(source_updated_at, fetched_at) DESC, fetched_at DESC, id DESC
LIMIT sqlc.arg(page_limit)::integer OFFSET sqlc.arg(page_offset)::integer;

-- name: CatalogBootstrapComplete :one
SELECT EXISTS (SELECT 1 FROM catalog_bootstrap_state WHERE locale = sqlc.arg(locale)::text AND completed_at IS NOT NULL)::boolean AS complete;

-- name: StartCatalogBootstrap :exec
INSERT INTO catalog_bootstrap_state(locale) VALUES (sqlc.arg(locale)::text) ON CONFLICT DO NOTHING;

-- name: CompleteCatalogBootstrap :exec
UPDATE catalog_bootstrap_state SET completed_at = now() WHERE locale = sqlc.arg(locale)::text;

-- name: SetCatalogSeriesLogo :exec
UPDATE catalog_series SET logo_object_key = sqlc.arg(object_key)::text, logo_synced_at = now()
WHERE id = sqlc.arg(id)::uuid AND source_logo_url = sqlc.arg(source_url)::text;

-- name: SetCatalogSetLogo :exec
UPDATE catalog_sets SET logo_object_key = sqlc.arg(object_key)::text, logo_synced_at = now()
WHERE id = sqlc.arg(id)::uuid AND source_logo_url = sqlc.arg(source_url)::text;

-- name: SetCatalogSetSymbol :exec
UPDATE catalog_sets SET symbol_object_key = sqlc.arg(object_key)::text, symbol_synced_at = now()
WHERE id = sqlc.arg(id)::uuid AND source_symbol_url = sqlc.arg(source_url)::text;

-- name: SetCatalogCardLow :exec
UPDATE catalog_cards SET image_low_object_key = sqlc.arg(object_key)::text
WHERE id = sqlc.arg(id)::uuid AND source_image_url = sqlc.arg(source_url)::text;

-- name: SetCatalogCardHigh :exec
UPDATE catalog_cards SET image_high_object_key = sqlc.arg(object_key)::text
WHERE id = sqlc.arg(id)::uuid AND source_image_url = sqlc.arg(source_url)::text;

-- name: ListPendingCatalogAssets :many
SELECT jsonb_build_object('id', id, 'source', source_logo_url, 'kind', 'series/logo', 'suffix', '.webp')::jsonb AS asset
FROM catalog_series
WHERE locale = sqlc.arg(locale)::text AND source_logo_url IS NOT NULL AND logo_object_key IS NULL
UNION ALL
SELECT jsonb_build_object('id', id, 'source', source_logo_url, 'kind', 'sets/logo', 'suffix', '.webp')::jsonb AS asset
FROM catalog_sets
WHERE locale = sqlc.arg(locale)::text AND source_logo_url IS NOT NULL AND logo_object_key IS NULL
UNION ALL
SELECT jsonb_build_object('id', id, 'source', source_symbol_url, 'kind', 'sets/symbol', 'suffix', '.webp')::jsonb AS asset
FROM catalog_sets
WHERE locale = sqlc.arg(locale)::text AND source_symbol_url IS NOT NULL AND symbol_object_key IS NULL
UNION ALL
SELECT jsonb_build_object('id', id, 'source', source_image_url, 'kind', 'cards/low', 'suffix', '/low.webp')::jsonb AS asset
FROM catalog_cards
WHERE locale = sqlc.arg(locale)::text AND source_image_url IS NOT NULL AND image_low_object_key IS NULL
UNION ALL
SELECT jsonb_build_object('id', id, 'source', source_image_url, 'kind', 'cards/high', 'suffix', '/high.webp')::jsonb AS asset
FROM catalog_cards
WHERE locale = sqlc.arg(locale)::text AND source_image_url IS NOT NULL AND image_high_object_key IS NULL;

-- name: CompleteCatalogCardImages :exec
UPDATE catalog_cards SET image_synced_at = now()
WHERE locale = sqlc.arg(locale)::text AND image_synced_at IS NULL
  AND image_low_object_key IS NOT NULL AND image_high_object_key IS NOT NULL;

-- name: TryCatalogLock :one
SELECT pg_try_advisory_lock(68390421)::boolean AS locked;

-- name: ReleaseCatalogLock :one
SELECT pg_advisory_unlock(68390421)::boolean AS unlocked;
