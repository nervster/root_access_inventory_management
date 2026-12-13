-- Pushing products to Shopify (inside one nursery, run through db.InTenant) --

-- name: LockProductSync :exec
-- One sync of a product at a time (until the transaction ends), so two can't both create it.
SELECT pg_advisory_xact_lock(hashtext('shopify.sync_product'), mod(@product_id::bigint, 2147483647)::integer);

-- name: ProductToSync :one
SELECT p.id, p.title, p.description, p.product_type, p.tags,
       sp.shopify_product_id
FROM products p
LEFT JOIN shopify_products sp ON sp.product_id = p.id AND sp.shop = @shop
WHERE p.organization_id = @organization_id AND p.id = @product_id;

-- name: VariantsToSync :many
-- The product's variants, smallest pot first, with their Shopify IDs if already pushed.
SELECT v.id, v.sku, v.price_cents, ps.name AS pot_size,
       sv.shopify_variant_id
FROM product_variants v
JOIN pot_sizes ps ON ps.id = v.pot_size_id
LEFT JOIN shopify_variants sv ON sv.variant_id = v.id AND sv.shop = @shop
WHERE v.organization_id = @organization_id AND v.product_id = @product_id
ORDER BY ps.sort_order, ps.name;

-- name: SaveShopifyProduct :exec
INSERT INTO shopify_products (organization_id, product_id, shop, shopify_product_id, synced_at, sync_error)
VALUES (@organization_id, @product_id, @shop, @shopify_product_id, now(), NULL)
ON CONFLICT (product_id, shop) DO UPDATE
SET shopify_product_id = excluded.shopify_product_id, synced_at = now(), sync_error = NULL;

-- name: SaveShopifySyncError :exec
INSERT INTO shopify_products (organization_id, product_id, shop, sync_error)
VALUES (@organization_id, @product_id, @shop, @sync_error)
ON CONFLICT (product_id, shop) DO UPDATE
SET sync_error = excluded.sync_error;

-- name: ForgetShopifyProduct :exec
-- The product was deleted in Shopify; the next sync creates it again.
DELETE FROM shopify_products WHERE product_id = @product_id AND shop = @shop;

-- name: ForgetShopifyVariants :exec
DELETE FROM shopify_variants
WHERE shop = @shop
  AND variant_id IN (SELECT id FROM product_variants WHERE product_id = @product_id);

-- name: SaveShopifyVariant :exec
-- Where its stock is kept carries over, unless it's a different Shopify variant now.
INSERT INTO shopify_variants (organization_id, variant_id, shop, shopify_variant_id, shopify_inventory_item_id)
VALUES (@organization_id, @variant_id, @shop, @shopify_variant_id, @shopify_inventory_item_id)
ON CONFLICT (variant_id, shop) DO UPDATE
SET shopify_variant_id        = excluded.shopify_variant_id,
    shopify_inventory_item_id = excluded.shopify_inventory_item_id,
    stocked_location_id       = CASE WHEN shopify_variants.shopify_inventory_item_id = excluded.shopify_inventory_item_id
                                     THEN shopify_variants.stocked_location_id END;

-- name: ForgetOtherShopifyVariants :exec
-- The product's variants no longer on the store (unpriced since, or replaced).
DELETE FROM shopify_variants
WHERE shop = @shop
  AND variant_id IN (SELECT id FROM product_variants WHERE product_id = @product_id)
  AND NOT variant_id = ANY(@keep::bigint[]);

-- Stock --

-- name: StockToSync :many
-- The product's SKUs on the store, each with its stock: its plants for sale with a photo (shoppers choose
-- plants by their photos), and held ones (ordered, still here until pickup).
SELECT v.id, v.sku, sv.shopify_inventory_item_id, sv.stocked_location_id,
       (SELECT count(*) FROM plants p
        WHERE p.organization_id = pr.organization_id
          AND p.plant_name_id = pr.plant_name_id
          AND p.variegation_id IS NOT DISTINCT FROM pr.variegation_id
          AND p.pot_size_id = v.pot_size_id
          AND (p.status = 'held'
               OR p.status = 'for_sale' AND EXISTS (SELECT 1 FROM plant_photos ph
                                                    WHERE ph.organization_id = p.organization_id AND ph.plant_id = p.id)))::integer AS stock
FROM product_variants v
JOIN products pr ON pr.id = v.product_id
JOIN shopify_variants sv ON sv.variant_id = v.id AND sv.shop = @shop
WHERE v.organization_id = @organization_id AND v.product_id = @product_id
ORDER BY v.id;

-- name: SetShopifyVariantStockedAt :exec
UPDATE shopify_variants
SET stocked_location_id = sqlc.narg(location_id)
WHERE shop = @shop AND variant_id = ANY(@variant_ids::bigint[]);

-- name: ProductsToSync :many
-- Every product worth pushing: with a price, or already on Shopify (to update or take off sale).
SELECT p.id
FROM products p
WHERE p.organization_id = @organization_id
  AND (EXISTS (SELECT 1 FROM product_variants v WHERE v.product_id = p.id AND v.price_cents IS NOT NULL)
       OR EXISTS (SELECT 1 FROM shopify_products sp WHERE sp.product_id = p.id AND sp.shop = @shop))
ORDER BY p.id;

-- name: ListShopifyProducts :many
-- How each product stands on the store, for Settings.
SELECT p.id AS product_id, p.title, sp.shopify_product_id, sp.synced_at, sp.sync_error
FROM shopify_products sp
JOIN products p ON p.id = sp.product_id
WHERE sp.organization_id = @organization_id AND sp.shop = @shop
ORDER BY sp.sync_error IS NULL, p.title;

-- Images --

-- name: PhotosToSync :many
-- The product's chosen photos in order, with the Shopify image each became, if already pushed.
SELECT pp.photo_id, ph.storage_key, sm.shopify_media_id
FROM product_photos pp
JOIN plant_photos ph ON ph.id = pp.photo_id
LEFT JOIN shopify_media sm ON sm.product_id = pp.product_id AND sm.photo_id = pp.photo_id AND sm.shop = @shop
WHERE pp.organization_id = @organization_id AND pp.product_id = @product_id
ORDER BY pp.position;

-- name: CustomPhotosToSync :many
-- The product's custom photos in order (they come before the chosen photos), with the Shopify image
-- each became, if already pushed.
SELECT c.id AS custom_photo_id, c.storage_key, cm.shopify_media_id
FROM product_custom_photos c
LEFT JOIN shopify_custom_media cm ON cm.custom_photo_id = c.id AND cm.shop = @shop
WHERE c.organization_id = @organization_id AND c.product_id = @product_id
ORDER BY c.position;

-- name: HasShopifyMedia :one
-- Whether Plant Stock has put images on the store's copy (then it keeps them matching, even at none).
SELECT EXISTS (SELECT 1 FROM shopify_media m WHERE m.product_id = @product_id AND m.shop = @shop
               UNION ALL
               SELECT 1 FROM shopify_custom_media cm WHERE cm.product_id = @product_id AND cm.shop = @shop);

-- name: SaveShopifyCustomMedia :exec
INSERT INTO shopify_custom_media (organization_id, product_id, custom_photo_id, shop, shopify_media_id)
VALUES (@organization_id, @product_id, @custom_photo_id, @shop, @shopify_media_id)
ON CONFLICT (custom_photo_id, shop) DO UPDATE SET shopify_media_id = excluded.shopify_media_id;

-- name: ForgetOtherShopifyCustomMedia :exec
DELETE FROM shopify_custom_media
WHERE product_id = @product_id AND shop = @shop AND NOT custom_photo_id = ANY(@keep::bigint[]);

-- name: SaveShopifyMedia :exec
INSERT INTO shopify_media (organization_id, product_id, photo_id, shop, shopify_media_id)
VALUES (@organization_id, @product_id, @photo_id, @shop, @shopify_media_id)
ON CONFLICT (product_id, photo_id, shop) DO UPDATE SET shopify_media_id = excluded.shopify_media_id;

-- name: ForgetOtherShopifyMedia :exec
DELETE FROM shopify_media
WHERE product_id = @product_id AND shop = @shop AND NOT photo_id = ANY(@keep::bigint[]);
