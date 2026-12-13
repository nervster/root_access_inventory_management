-- Custom product photos (issue #65): photos staff upload for a product as a whole (e.g. studio shots),
-- not of any one plant. On Shopify they come first among the product's images, so the first is the
-- listing's main picture; the photos chosen from plants (product_photos) follow, as before. Files live
-- in storage under orgs/<nursery>/products/<product>/.

-- +goose Up
CREATE TABLE product_custom_photos (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id  bigint      NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    product_id       bigint      NOT NULL,
    storage_key      text        NOT NULL UNIQUE, -- orgs/12/products/34/<uuid>.jpg
    position         integer     NOT NULL,        -- 0 is the main image
    uploaded_by      bigint      REFERENCES users (id) ON DELETE SET NULL,
    uploaded_by_name text,                        -- as it was then (see 00014)
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, id),
    -- Deferred, so a reorder can move every photo in one statement.
    UNIQUE (product_id, position) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (organization_id, product_id) REFERENCES products (organization_id, id) ON DELETE CASCADE
);

GRANT SELECT, INSERT, UPDATE, DELETE ON product_custom_photos TO nms_tenant;
ALTER TABLE product_custom_photos ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON product_custom_photos
    USING (organization_id = current_organization_id())
    WITH CHECK (organization_id = current_organization_id());

-- Which Shopify image each custom photo became, per store (as shopify_media does for plant photos).
CREATE TABLE shopify_custom_media (
    organization_id  bigint NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    product_id       bigint NOT NULL,
    custom_photo_id  bigint NOT NULL,
    shop             text   NOT NULL,
    shopify_media_id text   NOT NULL, -- gid://shopify/MediaImage/123
    PRIMARY KEY (custom_photo_id, shop),
    FOREIGN KEY (organization_id, product_id) REFERENCES products (organization_id, id) ON DELETE CASCADE,
    FOREIGN KEY (organization_id, custom_photo_id) REFERENCES product_custom_photos (organization_id, id) ON DELETE CASCADE
);
CREATE INDEX shopify_custom_media_product_idx ON shopify_custom_media (product_id, shop);

GRANT SELECT, INSERT, UPDATE, DELETE ON shopify_custom_media TO nms_tenant;
ALTER TABLE shopify_custom_media ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON shopify_custom_media
    USING (organization_id = current_organization_id())
    WITH CHECK (organization_id = current_organization_id());

-- Adding, reordering or deleting a custom photo changes the product's images: sync it, as for product_photos.
CREATE TRIGGER shopify_sync_on_custom_photo_change
    AFTER INSERT OR UPDATE OR DELETE ON product_custom_photos
    FOR EACH ROW EXECUTE FUNCTION queue_shopify_sync_on_photo_change();

-- +goose Down
DROP TRIGGER shopify_sync_on_custom_photo_change ON product_custom_photos;
DROP TABLE shopify_custom_media;
DROP TABLE product_custom_photos;
