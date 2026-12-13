package shopify

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/nervster/root_access_inventory_management/backend/internal/db/dbgen"
	"github.com/nervster/root_access_inventory_management/backend/internal/platform/storage"
)

// PhotoSource reads photos from storage (Google Cloud Storage, or SeaweedFS locally), or a fake in tests.
type PhotoSource interface {
	Open(ctx context.Context, key string) (io.ReadCloser, storage.FileInfo, error)
	ViewURL(ctx context.Context, key string) (string, error) // a link a browser can load, for an hour
}

// maxImageBytes is the most Plant Stock uploads per image (Shopify takes up to 20 MB; the app
// shrinks photos far below this).
const maxImageBytes = 20 << 20

// syncImage is one of a product's images on Shopify: a custom photo (uploaded for the product) or a
// photo of one of its plants (chosen for it). Exactly one of the IDs is set.
type syncImage struct {
	customPhotoID  int64
	plantPhotoID   int64
	storageKey     string
	shopifyMediaID *string // the Shopify image it became, if already pushed
}

func (i syncImage) String() string {
	if i.customPhotoID != 0 {
		return fmt.Sprintf("product-photo-%d", i.customPhotoID)
	}
	return fmt.Sprintf("plant-photo-%d", i.plantPhotoID)
}

// imagesToSync is the product's images in Shopify's order: its custom photos first (the first is the
// listing's main picture), then the photos chosen from its plants.
func imagesToSync(ctx context.Context, q *dbgen.Queries, orgID int64, shop string, productID int64) ([]syncImage, error) {
	custom, err := q.CustomPhotosToSync(ctx, dbgen.CustomPhotosToSyncParams{Shop: shop, OrganizationID: orgID, ProductID: productID})
	if err != nil {
		return nil, err
	}
	chosen, err := q.PhotosToSync(ctx, dbgen.PhotosToSyncParams{Shop: shop, OrganizationID: orgID, ProductID: productID})
	if err != nil {
		return nil, err
	}
	images := make([]syncImage, 0, len(custom)+len(chosen))
	for _, c := range custom {
		images = append(images, syncImage{customPhotoID: c.CustomPhotoID, storageKey: c.StorageKey, shopifyMediaID: c.ShopifyMediaID})
	}
	for _, c := range chosen {
		images = append(images, syncImage{plantPhotoID: c.PhotoID, storageKey: c.StorageKey, shopifyMediaID: c.ShopifyMediaID})
	}
	return images, nil
}

// files is the product's images for productSet, in order: photos already on the store by their
// Shopify ID, new ones uploaded first and sent by where they landed. fresh uploads every photo again (when the store's copy
// was deleted). ok is false when Plant Stock has never managed this product's images and has none
// to add, so whatever images the store has are left alone.
func (p productSync) files(ctx context.Context, fresh bool) (files []map[string]any, ok bool, err error) {
	if len(p.images) == 0 && !p.hasMedia {
		return nil, false, nil
	}
	var toUpload []int // indexes into p.images
	for i, image := range p.images {
		if image.shopifyMediaID == nil || fresh {
			toUpload = append(toUpload, i)
		}
	}
	uploaded, err := p.upload(ctx, toUpload)
	if err != nil {
		return nil, false, err
	}

	files = []map[string]any{} // empty, not nil: no photos left means none on the store either
	for i, image := range p.images {
		if source, ok := uploaded[i]; ok {
			files = append(files, map[string]any{"originalSource": source, "contentType": "IMAGE"})
		} else {
			// By ID: Shopify keeps the image as it is (by originalSource it would make a new copy).
			files = append(files, map[string]any{"id": *image.shopifyMediaID})
		}
	}
	return files, true, nil
}

const stageUploadsMutation = `mutation StageUploads($input: [StagedUploadInput!]!) {
  stagedUploadsCreate(input: $input) {
    stagedTargets { url resourceUrl parameters { name value } }
    userErrors { field message }
  }
}`

// upload sends the images at indexes (into p.images) to Shopify's storage (Shopify can't fetch them
// from our private bucket itself), returning where each landed, by index, for productSet to attach.
func (p productSync) upload(ctx context.Context, indexes []int) (map[int]string, error) {
	uploaded := map[int]string{}
	if len(indexes) == 0 {
		return uploaded, nil
	}

	files := make([]photoFile, len(indexes))
	input := make([]map[string]any, len(indexes))
	for i, index := range indexes {
		file, err := p.readPhoto(ctx, p.images[index])
		if err != nil {
			return nil, err
		}
		files[i] = file
		input[i] = map[string]any{
			"resource": "IMAGE", "httpMethod": "POST",
			"filename": file.name, "mimeType": file.contentType, "fileSize": strconv.Itoa(len(file.content)),
		}
	}

	var data struct {
		StagedUploadsCreate struct {
			StagedTargets []struct {
				URL         string `json:"url"`
				ResourceURL string `json:"resourceUrl"`
				Parameters  []struct{ Name, Value string }
			} `json:"stagedTargets"`
			UserErrors []struct{ Message string } `json:"userErrors"`
		} `json:"stagedUploadsCreate"`
	}
	if err := p.app.GraphQL(ctx, p.shop, p.token, stageUploadsMutation, map[string]any{"input": input}, &data); err != nil {
		return nil, err
	}
	targets := data.StagedUploadsCreate.StagedTargets
	if len(data.StagedUploadsCreate.UserErrors) > 0 || len(targets) != len(indexes) {
		return nil, fmt.Errorf("shopify image upload: %d targets for %d photos %v", len(targets), len(indexes), data.StagedUploadsCreate.UserErrors)
	}

	for i, target := range targets {
		params := make(map[string]string, len(target.Parameters))
		order := make([]string, len(target.Parameters))
		for j, param := range target.Parameters {
			params[param.Name], order[j] = param.Value, param.Name
		}
		if err := p.postFile(ctx, target.URL, order, params, files[i].name, files[i].content); err != nil {
			return nil, err
		}
		uploaded[indexes[i]] = target.ResourceURL
	}
	return uploaded, nil
}

// photoFile is a photo read from storage, ready to upload.
type photoFile struct {
	name, contentType string
	content           []byte
}

func (p productSync) readPhoto(ctx context.Context, photo syncImage) (file photoFile, err error) {
	reader, info, err := p.photos.Open(ctx, photo.storageKey)
	if err != nil {
		return file, fmt.Errorf("%s: %w", photo, err)
	}
	defer reader.Close()
	file.content, err = io.ReadAll(io.LimitReader(reader, maxImageBytes+1))
	if err != nil {
		return file, fmt.Errorf("%s: %w", photo, err)
	}
	if len(file.content) > maxImageBytes {
		return file, fmt.Errorf("%s is over %d MB", photo, maxImageBytes>>20)
	}
	file.contentType = info.ContentType
	extension := "jpg"
	if _, after, found := strings.Cut(info.ContentType, "/"); found && after != "jpeg" {
		extension = after // png, webp, heic, …
	}
	file.name = fmt.Sprintf("%s.%s", photo, extension)
	return file, nil
}

// postFile uploads content as a form, the way the staged target asks: its parameters (in order),
// then the file last.
func (p productSync) postFile(ctx context.Context, url string, order []string, params map[string]string, name string, content []byte) error {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, key := range order {
		if err := form.WriteField(key, params[key]); err != nil {
			return err
		}
	}
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		return err
	}
	if _, err := part.Write(content); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := p.app.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("upload image: %w: %v", ErrUnavailable, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 500))
		return fmt.Errorf("upload image: status %d: %s", response.StatusCode, detail)
	}
	return nil
}

// saveMedia records which Shopify image each photo became. productSet returns the product's images
// in the order they were sent; if the counts differ, the IDs are forgotten (to be safe), so the next
// sync uploads them again and replaces whatever is there.
func (p productSync) saveMedia(ctx context.Context, mediaIDs []string) error {
	keepPlant, keepCustom := []int64{}, []int64{}
	if len(mediaIDs) == len(p.images) {
		for i, image := range p.images {
			var err error
			if image.customPhotoID != 0 {
				err = p.q.SaveShopifyCustomMedia(ctx, dbgen.SaveShopifyCustomMediaParams{
					OrganizationID: p.orgID, ProductID: p.product.ID, CustomPhotoID: image.customPhotoID, Shop: p.shop, ShopifyMediaID: mediaIDs[i],
				})
				keepCustom = append(keepCustom, image.customPhotoID)
			} else {
				err = p.q.SaveShopifyMedia(ctx, dbgen.SaveShopifyMediaParams{
					OrganizationID: p.orgID, ProductID: p.product.ID, PhotoID: image.plantPhotoID, Shop: p.shop, ShopifyMediaID: mediaIDs[i],
				})
				keepPlant = append(keepPlant, image.plantPhotoID)
			}
			if err != nil {
				return err
			}
		}
	}
	err := p.q.ForgetOtherShopifyMedia(ctx, dbgen.ForgetOtherShopifyMediaParams{ProductID: p.product.ID, Shop: p.shop, Keep: keepPlant})
	if err != nil {
		return err
	}
	return p.q.ForgetOtherShopifyCustomMedia(ctx, dbgen.ForgetOtherShopifyCustomMediaParams{ProductID: p.product.ID, Shop: p.shop, Keep: keepCustom})
}
