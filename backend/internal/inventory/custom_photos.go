package inventory

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/nervster/root_access_inventory_management/backend/internal/auth"
	"github.com/nervster/root_access_inventory_management/backend/internal/db"
	"github.com/nervster/root_access_inventory_management/backend/internal/db/dbgen"
	"github.com/nervster/root_access_inventory_management/backend/internal/organization"
	"github.com/nervster/root_access_inventory_management/backend/internal/platform/web"
)

// Custom product photos (issue #65; "Profile Photos" on the Products page): photos uploaded for a product as a whole, not of one plant. On
// Shopify they come first among the product's images (shopify.imagesToSync), so the first one is the
// listing's main picture.

// maxCustomPhotos per product. With the 30 Option Photos, that's 40 images on Shopify at most.
const maxCustomPhotos = 10

var (
	ErrTooManyCustomPhotos = fmt.Errorf("a product can have at most %d Profile Photos", maxCustomPhotos)
	ErrCustomPhotoOrder    = errors.New("photoIds must list each of the product's custom photos once")
)

// customPhotoFolder is where a product's custom photos are kept.
func customPhotoFolder(orgID, productID int64) string {
	return fmt.Sprintf("orgs/%d/products/%d/", orgID, productID)
}

// --- Store ---

// AddCustomPhoto records an uploaded file as the product's last custom photo. It fails with
// ErrNotFound (the product), ErrTooManyCustomPhotos, or ErrNameTaken (the file is already recorded).
func (s *Store) AddCustomPhoto(ctx context.Context, orgID, productID int64, storageKey string, uploadedBy int64) error {
	return db.InTenant(ctx, s.conn, orgID, func(q *dbgen.Queries) error {
		if _, err := q.GetProduct(ctx, dbgen.GetProductParams{OrganizationID: orgID, ID: productID}); err != nil {
			return translate(err)
		}
		count, err := q.CountCustomPhotos(ctx, dbgen.CountCustomPhotosParams{OrganizationID: orgID, ProductID: productID})
		if err != nil {
			return err
		}
		if count >= maxCustomPhotos {
			return ErrTooManyCustomPhotos
		}
		_, err = q.CreateCustomPhoto(ctx, dbgen.CreateCustomPhotoParams{
			OrganizationID: orgID, ProductID: productID, StorageKey: storageKey, UploadedBy: &uploadedBy,
		})
		return translate(err)
	})
}

// ReorderCustomPhotos puts the product's custom photos in the order of photoIDs, which must list each
// of them exactly once. It fails with ErrNotFound (the product) or ErrCustomPhotoOrder.
func (s *Store) ReorderCustomPhotos(ctx context.Context, orgID, productID int64, photoIDs []int64) error {
	seen := map[int64]bool{}
	for _, id := range photoIDs {
		if seen[id] {
			return ErrCustomPhotoOrder
		}
		seen[id] = true
	}
	return db.InTenant(ctx, s.conn, orgID, func(q *dbgen.Queries) error {
		if _, err := q.GetProduct(ctx, dbgen.GetProductParams{OrganizationID: orgID, ID: productID}); err != nil {
			return translate(err)
		}
		count, err := q.CountCustomPhotos(ctx, dbgen.CountCustomPhotosParams{OrganizationID: orgID, ProductID: productID})
		if err != nil {
			return err
		}
		moved, err := q.ReorderCustomPhotos(ctx, dbgen.ReorderCustomPhotosParams{OrganizationID: orgID, ProductID: productID, PhotoIds: photoIDs})
		if err != nil {
			return err
		}
		// Every photo named, and every name one of this product's photos; otherwise roll back.
		if int(count) != len(photoIDs) || int(moved) != len(photoIDs) {
			return ErrCustomPhotoOrder
		}
		return nil
	})
}

// DeleteCustomPhoto removes one of the product's custom photos and returns where its file is, or
// fails with ErrNotFound.
func (s *Store) DeleteCustomPhoto(ctx context.Context, orgID, productID, photoID int64) (storageKey string, err error) {
	err = db.InTenant(ctx, s.conn, orgID, func(q *dbgen.Queries) error {
		storageKey, err = q.DeleteCustomPhoto(ctx, dbgen.DeleteCustomPhotoParams{OrganizationID: orgID, ProductID: productID, ID: photoID})
		return translate(err)
	})
	return storageKey, err
}

// --- Handlers ---
//
// Uploading takes the same three steps as plant photos (photos.go): a signed upload link, the browser's
// PUT straight to storage, then recording the file. Each step that changes something answers with the
// whole product, so the page shows the new order at once.

type customPhotoResponse struct {
	ID         int64     `json:"id"`
	ViewURL    string    `json:"viewUrl"` // valid for an hour
	UploadedBy *string   `json:"uploadedBy"`
	CreatedAt  time.Time `json:"createdAt"`
}

// productFromRoute resolves :productId, writing a 404 if the nursery has no such product.
func (h handler) productFromRoute(c *gin.Context) (int64, bool) {
	productID, ok := web.IDParam(c, "productId")
	if ok {
		_, err := h.store.Product(c.Request.Context(), organization.CurrentAccess(c).OrganizationID, productID)
		switch {
		case errors.Is(err, ErrNotFound):
			ok = false
		case err != nil:
			web.FailInternal(c, err)
			return 0, false
		}
	}
	if !ok {
		web.Fail(c, http.StatusNotFound, "product not found")
	}
	return productID, ok
}

// customPhotoUploadLink handles POST /products/:productId/custom-photos/upload-link {contentType}.
func (h handler) customPhotoUploadLink(c *gin.Context) {
	var req struct {
		ContentType string `json:"contentType"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		web.Fail(c, http.StatusBadRequest, "request body must be JSON")
		return
	}
	extension, ok := photoTypes[req.ContentType]
	if !ok {
		web.Fail(c, http.StatusBadRequest, "photos must be JPEG, PNG, or WebP")
		return
	}
	productID, ok := h.productFromRoute(c)
	if !ok {
		return
	}
	key := customPhotoFolder(organization.CurrentAccess(c).OrganizationID, productID) + uuid.NewString() + "." + extension
	url, err := h.photos.UploadURL(c.Request.Context(), key, req.ContentType)
	if err != nil {
		web.FailInternal(c, err)
		return
	}
	c.JSON(http.StatusOK, uploadLinkResponse{UploadURL: url, ContentType: req.ContentType, Key: key, MaxBytes: maxPhotoBytes})
}

// addCustomPhoto handles POST /products/:productId/custom-photos {key}: the uploaded file becomes the
// product's last custom photo.
func (h handler) addCustomPhoto(c *gin.Context) {
	access := organization.CurrentAccess(c)
	var req struct {
		Key string `json:"key"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		web.Fail(c, http.StatusBadRequest, "request body must be JSON")
		return
	}
	productID, ok := h.productFromRoute(c)
	if !ok {
		return
	}
	// Only files in this product's own folder, so nobody can claim another product's or nursery's file.
	if !strings.HasPrefix(req.Key, customPhotoFolder(access.OrganizationID, productID)) || strings.Contains(req.Key, "..") {
		web.Fail(c, http.StatusBadRequest, "that file isn't this product's upload")
		return
	}

	ctx := c.Request.Context()
	info, exists, err := h.photos.Stat(ctx, req.Key)
	switch {
	case err != nil:
		web.FailInternal(c, err)
		return
	case !exists:
		web.Fail(c, http.StatusBadRequest, "the photo hasn't been uploaded yet")
		return
	case info.Size > maxPhotoBytes || photoTypes[info.ContentType] == "":
		h.deleteFile(ctx, req.Key)
		web.Fail(c, http.StatusBadRequest, "photos must be JPEG, PNG, or WebP images of at most 10 MB")
		return
	}

	err = h.store.AddCustomPhoto(ctx, access.OrganizationID, productID, req.Key, auth.CurrentUser(c).ID)
	switch {
	case errors.Is(err, ErrNotFound):
		web.Fail(c, http.StatusNotFound, "product not found")
	case errors.Is(err, ErrTooManyCustomPhotos):
		h.deleteFile(ctx, req.Key)
		web.Fail(c, http.StatusConflict, ErrTooManyCustomPhotos.Error())
	case errors.Is(err, ErrNameTaken):
		web.Fail(c, http.StatusConflict, "this photo is already saved")
	case err != nil:
		web.FailInternal(c, err)
	default:
		h.respondWithProduct(c, productID, http.StatusCreated)
	}
}

// reorderCustomPhotos handles PUT /products/:productId/custom-photos/order {photoIds}: every custom
// photo, in the new order (the first is the listing's main picture).
func (h handler) reorderCustomPhotos(c *gin.Context) {
	productID, ok := web.IDParam(c, "productId")
	if !ok {
		web.Fail(c, http.StatusNotFound, "product not found")
		return
	}
	var req struct {
		PhotoIDs []int64 `json:"photoIds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.PhotoIDs == nil {
		web.Fail(c, http.StatusBadRequest, "send photoIds: the custom photos in their new order")
		return
	}
	err := h.store.ReorderCustomPhotos(c.Request.Context(), organization.CurrentAccess(c).OrganizationID, productID, req.PhotoIDs)
	switch {
	case errors.Is(err, ErrNotFound):
		web.Fail(c, http.StatusNotFound, "product not found")
	case errors.Is(err, ErrCustomPhotoOrder):
		web.Fail(c, http.StatusBadRequest, ErrCustomPhotoOrder.Error())
	case err != nil:
		web.FailInternal(c, err)
	default:
		h.respondWithProduct(c, productID, http.StatusOK)
	}
}

// deleteCustomPhoto handles DELETE /products/:productId/custom-photos/:photoId.
func (h handler) deleteCustomPhoto(c *gin.Context) {
	productID, ok := web.IDParam(c, "productId")
	photoID, photoOK := web.IDParam(c, "photoId")
	if !ok || !photoOK {
		web.Fail(c, http.StatusNotFound, "photo not found")
		return
	}
	key, err := h.store.DeleteCustomPhoto(c.Request.Context(), organization.CurrentAccess(c).OrganizationID, productID, photoID)
	switch {
	case errors.Is(err, ErrNotFound):
		web.Fail(c, http.StatusNotFound, "photo not found")
		return
	case err != nil:
		web.FailInternal(c, err)
		return
	}
	h.deleteFile(c.Request.Context(), key)
	h.respondWithProduct(c, productID, http.StatusOK)
}
