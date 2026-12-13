package inventory

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/nervster/root_access_inventory_management/backend/internal/platform/storage"
)

// uploadCustomPhoto runs the three upload steps for a product's custom photo as `as`, "uploading" a
// file of the given type and size, and returns the product as the last step answered and the file's key.
func (n *repotNursery) uploadCustomPhoto(as string, productID int64, contentType string, size int64, wantStatus int) (productResponse, string) {
	n.t.Helper()
	path := fmt.Sprintf("/api/orgs/{org}/products/%d/custom-photos", productID)
	var link uploadLinkResponse
	_ = json.Unmarshal(n.expect(as, "POST", path+"/upload-link", `{"contentType":"image/jpeg"}`, 200).Body.Bytes(), &link)
	n.photos.files[link.Key] = storage.FileInfo{Size: size, ContentType: contentType}

	var product productResponse
	_ = json.Unmarshal(n.expect(as, "POST", path, fmt.Sprintf(`{"key":%q}`, link.Key), wantStatus).Body.Bytes(), &product)
	return product, link.Key
}

func customPhotoIDs(p productResponse) []int64 {
	var ids []int64
	for _, photo := range p.CustomPhotos {
		ids = append(ids, photo.ID)
	}
	return ids
}

func TestCustomPhotos(t *testing.T) {
	n := newRepotNursery(t)
	n.repot(fmt.Sprintf(`{"potSizeId":%d,"batchId":%d}`, n.small.ID, n.batch.ID), 200)
	n.markForSale(fmt.Sprintf(`{"batchId":%d}`, n.batch.ID), 200)
	product := n.product(dragonScale)
	if product.CustomPhotos == nil || len(product.CustomPhotos) != 0 {
		t.Fatalf("custom photos = %#v before any upload, want an empty list", product.CustomPhotos)
	}

	// Uploaded photos are added in order, with who uploaded them and a view link.
	_, studioKey := n.uploadCustomPhoto("owner", product.ID, "image/jpeg", 1000, 201)
	after, _ := n.uploadCustomPhoto("owner", product.ID, "image/png", 1000, 201)
	if len(after.CustomPhotos) != 2 {
		t.Fatalf("custom photos = %+v, want 2", after.CustomPhotos)
	}
	studio, side := after.CustomPhotos[0], after.CustomPhotos[1]
	if studio.ViewURL == "" || studio.UploadedBy == nil {
		t.Errorf("custom photo %+v, want a view link and the uploader's name", studio)
	}

	// Reorder: the second becomes the main picture.
	reorder := func(as string, ids []int64, wantStatus int) {
		t.Helper()
		body, _ := json.Marshal(map[string][]int64{"photoIds": ids})
		n.expect(as, "PUT", fmt.Sprintf("/api/orgs/{org}/products/%d/custom-photos/order", product.ID), string(body), wantStatus)
	}
	reorder("owner", []int64{side.ID, studio.ID}, 200)
	if got := customPhotoIDs(n.product(dragonScale)); fmt.Sprint(got) != fmt.Sprint([]int64{side.ID, studio.ID}) {
		t.Errorf("custom photos = %v after reordering, want %d then %d", got, side.ID, studio.ID)
	}

	// Refused reorders change nothing: one left out, one twice, a photo that isn't this product's, none.
	reorder("owner", []int64{side.ID}, 400)
	reorder("owner", []int64{side.ID, side.ID}, 400)
	reorder("owner", []int64{side.ID, 999999}, 400)
	n.expect("owner", "PUT", fmt.Sprintf("/api/orgs/{org}/products/%d/custom-photos/order", product.ID), `{}`, 400)
	if got := customPhotoIDs(n.product(dragonScale)); fmt.Sprint(got) != fmt.Sprint([]int64{side.ID, studio.ID}) {
		t.Errorf("custom photos = %v after refused reorders, want them unchanged", got)
	}

	// Refused uploads: a file outside the product's folder, a file that isn't an image (deleted), one
	// recorded twice, Staff (listings.manage), another nursery.
	path := fmt.Sprintf("/api/orgs/{org}/products/%d/custom-photos", product.ID)
	plantKey := fmt.Sprintf("orgs/%d/plants/1/x.jpg", n.org.ID)
	n.photos.files[plantKey] = storage.FileInfo{Size: 10, ContentType: "image/jpeg"}
	n.expect("owner", "POST", path, fmt.Sprintf(`{"key":%q}`, plantKey), 400)
	_, pdfKey := n.uploadCustomPhoto("owner", product.ID, "application/pdf", 1000, 400)
	if _, kept := n.photos.files[pdfKey]; kept {
		t.Error("a refused non-image upload was left in storage")
	}
	n.expect("owner", "POST", path, fmt.Sprintf(`{"key":%q}`, studioKey), 409)
	n.expect("staff", "POST", path+"/upload-link", `{"contentType":"image/jpeg"}`, 403)
	n.expect("rival", "POST", path+"/upload-link", `{"contentType":"image/jpeg"}`, 404)
	n.expect("owner", "POST", "/api/orgs/{org}/products/999999/custom-photos/upload-link", `{"contentType":"image/jpeg"}`, 404)

	// At most 10 per product; the 11th file is removed from storage.
	for range maxCustomPhotos - 2 {
		n.uploadCustomPhoto("owner", product.ID, "image/jpeg", 1000, 201)
	}
	_, extraKey := n.uploadCustomPhoto("owner", product.ID, "image/jpeg", 1000, 409)
	if _, kept := n.photos.files[extraKey]; kept {
		t.Error("the refused 11th photo was left in storage")
	}

	// Delete: gone from the product and from storage. The plant-photo images are untouched.
	n.expect("staff", "DELETE", fmt.Sprintf("%s/%d", path, studio.ID), "", 403)
	n.expect("owner", "DELETE", fmt.Sprintf("%s/%d", path, studio.ID), "", 200)
	n.expect("owner", "DELETE", fmt.Sprintf("%s/%d", path, studio.ID), "", 404)
	if _, kept := n.photos.files[studioKey]; kept {
		t.Error("a deleted custom photo's file is still in storage")
	}
	for _, id := range customPhotoIDs(n.product(dragonScale)) {
		if id == studio.ID {
			t.Errorf("custom photo %d still listed after deleting it", id)
		}
	}
	if got := n.product(dragonScale).CustomPhotos; len(got) != maxCustomPhotos-1 {
		t.Errorf("%d custom photos after deleting one, want %d", len(got), maxCustomPhotos-1)
	}
}
