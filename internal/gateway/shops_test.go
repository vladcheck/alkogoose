package gateway

import (
	"net/http"
	"testing"
)

// Ticket #9: GET /v1/shops serves the picker roster with q search + limit.
func TestShopList(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	get := func(query string) []map[string]any {
		t.Helper()
		rec := doReq(t, s, http.MethodGet, "/v1/shops"+query, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/shops%s code=%d body=%s", query, rec.Code, rec.Body.String())
		}
		var out struct {
			Shops []map[string]any `json:"shops"`
		}
		decodeBody(t, rec.Body.Bytes(), &out)
		if out.Shops == nil {
			t.Fatalf("shops is null, want an array")
		}

		return out.Shops
	}
	all := get("")
	if len(all) != 3 {
		t.Fatalf("shops = %d, want the seeded roster of 3", len(all))
	}
	for _, sh := range all {
		for _, k := range []string{"id", "name", "address_line", "city"} {
			if _, ok := sh[k]; !ok {
				t.Fatalf("shop missing %q: %v", k, sh)
			}
		}
	}
	if got := get("?q=tverskaya"); len(got) != 1 {
		t.Fatalf("q=tverskaya matched %d shops, want 1", len(got))
	}
	if got := get("?q=ALKOgoose"); len(got) != 3 {
		t.Fatalf("case-insensitive q matched %d shops, want 3", len(got))
	}
	if got := get(
		"?q=" + "%D0%B4%D0%BC%D0%B8%D1%82%D1%80%D0%BE%D0%B2%D1%81%D0%BA%D0%BE%D0%B5",
	); len(
		got,
	) != 1 {
		t.Fatalf("address-line q matched %d shops, want 1", len(got))
	}
	if got := get("?q=no-such-shop"); len(got) != 0 {
		t.Fatalf("unmatched q returned %d shops, want empty array", len(got))
	}
	if got := get("?limit=1"); len(got) != 1 {
		t.Fatalf("limit=1 returned %d shops, want 1", len(got))
	}
	if got := get("?limit=2"); len(got) != 2 {
		t.Fatalf("limit=2 returned %d shops, want 2", len(got))
	}
	if got := get("?limit=0"); len(got) != 3 {
		t.Fatalf("limit=0 returned %d shops, want default 20 (all 3)", len(got))
	}
}
