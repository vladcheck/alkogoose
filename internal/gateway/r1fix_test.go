package gateway

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

// errStoreBoom forces unexpected store failures (e.g. SQL/driver errors)
// through the cart paths that must map them to 5xx.
type errStoreBoom struct {
	store.Store
}

func (e errStoreBoom) SetCartShop(userID, shopID string) error {
	return errors.New(`ERROR: column "shop_id" does not exist (SQLSTATE 42703)`)
}

func (e errStoreBoom) ReplaceCart(userID string, lines []store.CartLine) error {
	return errors.New(`ERROR: column "shop_id" does not exist (SQLSTATE 42703)`)
}

func newBoomServer(t *testing.T) (*Server, string) {
	t.Helper()
	base := newTestServer()
	s := New(errStoreBoom{base.Store}, base.Auth, "whsecret")
	tok, _ := registerToken(t, s, "boom@x.t")
	return s, tok
}

func TestR1CartShopSetStoreFailureIs500(t *testing.T) {
	t.Parallel()
	s, tok := newBoomServer(t)
	rec := doReq(t, s, http.MethodPut, "/v1/cart/shop", tok, map[string]string{"shop_id": "x"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d body=%s, want 500", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SQLSTATE") {
		t.Fatalf("raw store error leaked: %s", rec.Body.String())
	}
}

func TestR1CartPutStoreFailureIs500(t *testing.T) {
	t.Parallel()
	s, tok := newBoomServer(t)
	pid := firstCatalogID(t, s)
	rec := doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []map[string]any{{"product_id": pid, "qty": 1}},
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d body=%s, want 500", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "SQLSTATE") {
		t.Fatalf("raw store error leaked: %s", rec.Body.String())
	}
}

func TestR1RegisterEmitsStringRoles(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	rec := doReq(t, s, http.MethodPost, "/v1/auth/register", "", registerBody("strroles@x.t"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		User struct {
			Roles []string `json:"roles"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.User.Roles) != 1 || out.User.Roles[0] != "buyer" {
		t.Fatalf("roles=%v body=%s, want [buyer]", out.User.Roles, rec.Body.String())
	}
}

func TestR1AdminRoleAssignAcceptsStringEnum(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	buyerTok, _ := registerToken(t, s, "rolebuyer@x.t")
	_ = buyerTok
	admin, _ := s.Store.UserByEmail("rolebuyer@x.t")
	admin, _ = s.Store.SetUserRole(admin.ID, auth.AdminRole)
	adminTok, err := s.Auth.SignAccess(admin.ID, []auth.UserRole{auth.AdminRole})
	if err != nil {
		t.Fatal(err)
	}
	target, _ := registerToken(t, s, "roletarget@x.t")
	_ = target
	tu, _ := s.Store.UserByEmail("roletarget@x.t")
	rec := doReq(t, s, http.MethodPost, "/v1/admin/users/"+tu.ID+"/roles", adminTok,
		map[string]string{"role": "admin"})
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	var out struct {
		Roles []string `json:"roles"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Roles) != 1 || out.Roles[0] != "admin" {
		t.Fatalf("roles=%v body=%s, want [admin]", out.Roles, rec.Body.String())
	}
}
