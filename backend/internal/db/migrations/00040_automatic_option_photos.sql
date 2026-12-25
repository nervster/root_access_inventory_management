-- Option Photos (product_photos) fill themselves in: each plant for sale shows its latest photo on its
-- product, and drops off when it's sold, ordered, returned, discarded or taken off sale. Triggers do it, so
-- every way a plant changes is covered. Staff can still reorder, remove and add photos; what they remove
-- stays off until that plant gets another photo or goes on sale again.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION add_option_photo(option_product bigint, option_photo bigint, at_position integer) RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
    -- 30 matches maxProductImages in products.go: a first sync must upload them all within one job.
    IF (SELECT count(*) FROM product_photos WHERE product_id = option_product) >= 30 THEN
        RETURN;
    END IF;
    INSERT INTO product_photos (organization_id, product_id, photo_id, position)
    SELECT organization_id, option_product, id,
           coalesce(at_position, (SELECT coalesce(max(position) + 1, 0) FROM product_photos WHERE product_id = option_product))
    FROM plant_photos WHERE id = option_photo
    ON CONFLICT (product_id, photo_id) DO NOTHING;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION latest_plant_photo(of_plant bigint) RETURNS bigint
    LANGUAGE sql STABLE
    AS $$ SELECT id FROM plant_photos WHERE plant_id = of_plant ORDER BY taken_at DESC, id DESC LIMIT 1 $$;
-- +goose StatementEnd

-- Makes one plant's Option Photo right: its latest photo if it's for sale, otherwise none.
-- +goose StatementBegin
CREATE FUNCTION refresh_option_photo(of_plant bigint) RETURNS void
    LANGUAGE plpgsql
    AS $$
DECLARE
    plant       plants%ROWTYPE;
    new_product bigint;
    new_photo   bigint;
    old_spot    integer;
    left_product bigint;
    next_photo  bigint;
BEGIN
    SELECT * INTO plant FROM plants WHERE id = of_plant;
    IF NOT FOUND THEN
        RETURN;
    END IF;

    IF plant.status = 'for_sale' THEN
        new_photo := latest_plant_photo(of_plant);
        -- Locked, so two plants added at once don't both take the product's next position.
        SELECT id INTO new_product FROM products
        WHERE organization_id = plant.organization_id
          AND plant_name_id = plant.plant_name_id
          AND variegation_id IS NOT DISTINCT FROM plant.variegation_id
        FOR NO KEY UPDATE;
    END IF;

    IF new_product IS NOT NULL AND new_photo IS NOT NULL THEN
        SELECT min(pp.position) INTO old_spot
        FROM product_photos pp JOIN plant_photos ph ON ph.id = pp.photo_id
        WHERE ph.plant_id = of_plant AND pp.product_id = new_product;
    END IF;

    -- The photo already in place stays as it is, so nothing is sent to Shopify again for no reason.
    FOR left_product IN
        DELETE FROM product_photos pp USING plant_photos ph
        WHERE ph.id = pp.photo_id AND ph.plant_id = of_plant
          AND NOT (coalesce(pp.product_id = new_product AND pp.photo_id = new_photo, false))
        RETURNING pp.product_id
    LOOP
        -- A full product that lost a photo has room for the next plant that didn't fit.
        IF left_product IS DISTINCT FROM new_product
           AND (SELECT count(*) FROM product_photos WHERE product_id = left_product) = 29 THEN
            SELECT latest_plant_photo(p.id) INTO next_photo
            FROM products pr
            JOIN plants p ON p.organization_id = pr.organization_id
                         AND p.plant_name_id = pr.plant_name_id
                         AND p.variegation_id IS NOT DISTINCT FROM pr.variegation_id
            WHERE pr.id = left_product AND p.status = 'for_sale' AND p.id <> of_plant
              AND latest_plant_photo(p.id) IS NOT NULL
              AND NOT EXISTS (SELECT 1 FROM product_photos pp JOIN plant_photos ph ON ph.id = pp.photo_id
                              WHERE pp.product_id = left_product AND ph.plant_id = p.id)
            ORDER BY p.created_at, p.id
            LIMIT 1;
            IF next_photo IS NOT NULL THEN
                PERFORM add_option_photo(left_product, next_photo, NULL);
            END IF;
        END IF;
    END LOOP;

    IF new_product IS NOT NULL AND new_photo IS NOT NULL THEN
        PERFORM add_option_photo(new_product, new_photo, old_spot);
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION refresh_option_photo_on_plant_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM refresh_option_photo(NEW.id);
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION refresh_option_photo_on_photo_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    changed plant_photos%ROWTYPE;
BEGIN
    IF TG_OP = 'DELETE' THEN changed := OLD; ELSE changed := NEW; END IF;
    -- Only plants for sale: a growing plant's photos are on a product because staff chose them.
    PERFORM refresh_option_photo(id) FROM plants WHERE id = changed.plant_id AND status = 'for_sale';
    RETURN NULL;
END
$$;
-- +goose StatementEnd

-- Marking plants for sale creates their product just after, so its photos are added then.
-- +goose StatementBegin
CREATE FUNCTION fill_option_photos_on_new_product() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM refresh_option_photo(p.id)
    FROM (SELECT id FROM plants
          WHERE organization_id = NEW.organization_id
            AND plant_name_id = NEW.plant_name_id
            AND variegation_id IS NOT DISTINCT FROM NEW.variegation_id
            AND status = 'for_sale'
          ORDER BY created_at, id) p;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER option_photo_on_plant_change
    AFTER UPDATE OF status, plant_name_id, variegation_id ON plants
    FOR EACH ROW
    WHEN ((OLD.status, OLD.plant_name_id, OLD.variegation_id) IS DISTINCT FROM (NEW.status, NEW.plant_name_id, NEW.variegation_id))
    EXECUTE FUNCTION refresh_option_photo_on_plant_change();

CREATE TRIGGER option_photo_on_photo_change
    AFTER INSERT OR DELETE OR UPDATE OF taken_at ON plant_photos
    FOR EACH ROW EXECUTE FUNCTION refresh_option_photo_on_photo_change();

CREATE TRIGGER option_photos_on_new_product
    AFTER INSERT ON products
    FOR EACH ROW EXECUTE FUNCTION fill_option_photos_on_new_product();

-- Existing products: drop plants that have left first, so their places are free, then fill in the rest.
DELETE FROM product_photos pp
USING plant_photos ph, plants p
WHERE ph.id = pp.photo_id AND p.id = ph.plant_id AND p.status NOT IN ('growing', 'for_sale');

SELECT refresh_option_photo(p.id)
FROM (SELECT id FROM plants WHERE status = 'for_sale' ORDER BY created_at, id) p;

-- +goose Down
DROP TRIGGER option_photos_on_new_product ON products;
DROP TRIGGER option_photo_on_photo_change ON plant_photos;
DROP TRIGGER option_photo_on_plant_change ON plants;
DROP FUNCTION fill_option_photos_on_new_product();
DROP FUNCTION refresh_option_photo_on_photo_change();
DROP FUNCTION refresh_option_photo_on_plant_change();
DROP FUNCTION refresh_option_photo(bigint);
DROP FUNCTION latest_plant_photo(bigint);
DROP FUNCTION add_option_photo(bigint, bigint, integer);
