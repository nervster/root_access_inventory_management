-- Custom product photos (migration 00039). Inside one nursery (run through db.InTenant) --

-- name: CreateCustomPhoto :one
-- Added last. uploaded_by_name: the uploader's name as it is now (see migration 00014).
INSERT INTO product_custom_photos (organization_id, product_id, storage_key, position, uploaded_by, uploaded_by_name)
VALUES (@organization_id, @product_id, @storage_key,
        (SELECT coalesce(max(position) + 1, 0) FROM product_custom_photos WHERE product_id = @product_id),
        @uploaded_by, current_user_name())
RETURNING *;

-- name: ListCustomPhotos :many
-- The nursery's custom photos (or one product's), each product's in order.
SELECT * FROM product_custom_photos
WHERE organization_id = @organization_id
  AND (sqlc.narg(product_id)::bigint IS NULL OR product_id = sqlc.narg(product_id))
ORDER BY product_id, position;

-- name: CountCustomPhotos :one
SELECT count(*) FROM product_custom_photos
WHERE organization_id = @organization_id AND product_id = @product_id;

-- name: ReorderCustomPhotos :execrows
-- @photo_ids in their new order: the first becomes position 0. Rows not in the list are left alone,
-- so the caller checks the count matches.
UPDATE product_custom_photos c
SET position = ordered.position
FROM (SELECT id, (ordinality - 1)::integer AS position
      FROM unnest(@photo_ids::bigint[]) WITH ORDINALITY AS t(id, ordinality)) ordered
WHERE c.organization_id = @organization_id AND c.product_id = @product_id AND c.id = ordered.id;

-- name: DeleteCustomPhoto :one
DELETE FROM product_custom_photos
WHERE organization_id = @organization_id AND product_id = @product_id AND id = @id
RETURNING storage_key;
