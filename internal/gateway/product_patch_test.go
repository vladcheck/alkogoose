package gateway

import (
	"reflect"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestProductPatchPhotos(t *testing.T) {
	t.Parallel()
	var p store.Product
	p.PhotoURLs = []string{"https://example.com/old.jpg", "/v1/uploads/old/blob"}
	name := "new name"
	var patch productPatchBody
	patch.Name = &name
	applyProductPatch(&p, patch)
	if len(p.PhotoURLs) != 2 {
		t.Fatalf("omitted photos changed: %v", p.PhotoURLs)
	}
	patch.PhotoMediaIDs = []string{"new"}
	patch.RetainPhotoURLs = []string{
		"https://example.com/old.jpg", "https://example.com/injected.jpg",
	}
	applyProductPatch(&p, patch)
	want := []string{"https://example.com/old.jpg", "/v1/uploads/new/blob"}
	if !reflect.DeepEqual(p.PhotoURLs, want) {
		t.Fatalf("photos = %v, want %v", p.PhotoURLs, want)
	}
	patch.PhotoMediaIDs = []string{}
	patch.RetainPhotoURLs = nil
	applyProductPatch(&p, patch)
	if len(p.PhotoURLs) != 0 {
		t.Fatalf("photos not removed: %v", p.PhotoURLs)
	}
}

func TestProductKindsMatchCatalog(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{
		"wine", "beer", "spirits", "liqueur", "champagne", "cider", "whiskey", "vodka",
		"cognac", "rum", "gin", "tequila", "vermouth", "sake", "mead", "bitter",
	} {
		if !validProductKind(kind) {
			t.Errorf("kind %q rejected", kind)
		}
	}
	if validProductKind("unknown") {
		t.Fatal("unknown kind accepted")
	}
}
