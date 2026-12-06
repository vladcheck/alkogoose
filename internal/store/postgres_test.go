package store_test

// Postgres parity suite. Runs against a REAL postgres (compose db on :5433
// or TEST_DATABASE_URL) using a throwaway database per test that is migrated
// with db.MigrateUp (the embedded goose files production boot applies) and
// dropped afterwards — the shared dev database is never touched. Skips
// gracefully when no DB is reachable.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func testDSN(t *testing.T) string {
	t.Helper()
	if dsn := os.Getenv("TEST_DATABASE_URL"); dsn != "" {
		return dsn
	}
	// Passwordless compose default: works only with trust auth, else Skip.
	return "postgres://alkogoose@localhost:5433/alkogoose?sslmode=disable"
}

// newTestPostgres creates a throwaway migrated database and returns a store on it.
func newTestPostgres(t *testing.T) *store.Postgres {
	t.Helper()
	ctx := context.Background()
	dsn := testDSN(t)

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Skipf("bad TEST_DATABASE_URL: %v", err)
	}
	dbName := fmt.Sprintf("pgtest_%d_%d", os.Getpid(), time.Now().UTC().UnixNano())
	adminCfg := cfg.Copy()
	adminCfg.ConnConfig.Database = "postgres"
	admin, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	defer admin.Close()
	err = admin.Ping(ctx)
	if err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	_, err = admin.Exec(ctx, `CREATE DATABASE "`+dbName+`"`)
	if err != nil {
		t.Skipf("cannot create throwaway db: %v", err)
	}

	// Schema comes from the embedded goose migrations via db.MigrateUp —
	// the same path production boot takes, so no per-file list to keep
	// in sync (see #14).
	err = db.MigrateUp(dsnWithDB(dsn, dbName))
	if err != nil {
		t.Fatalf("migrate throwaway db: %v", err)
	}

	st, err := store.NewPostgres(ctx, dsnWithDB(dsn, dbName))
	if err != nil {
		t.Fatalf("NewPostgres: %v", err)
	}
	t.Cleanup(func() {
		st.Close()
		admin2, err := pgxpool.NewWithConfig(ctx, adminCfg)
		if err != nil {
			return
		}
		defer admin2.Close()
		admin2.Exec(ctx, `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`)
	})

	return st
}

func dsnWithDB(dsn, db string) string {
	// NOTE: pgx Config.ConnString() returns the originally parsed string and
	// ignores later field changes, so rewrite the URL textually instead.
	u, err := url.Parse(dsn)
	if err != nil {
		return dsn
	}
	u.Path = "/" + db

	return u.String()
}

func mustUser(t *testing.T, st *store.Postgres, email string) store.User {
	t.Helper()
	u, err := st.CreateUser(email, "hash", auth.BuyerRole)
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", email, err)
	}

	return u
}

func mustProduct(t *testing.T, st *store.Postgres, sku string) store.Product {
	t.Helper()
	pr, err := st.CreateProduct(
		store.Product{
			ID: "", SKU: sku, Name: "Prod " + sku, Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 1000,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	if err != nil {
		t.Fatalf("CreateProduct(%s): %v", sku, err)
	}

	return pr
}

func TestPostgresUserCreateDupConflict(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	u := mustUser(t, st, "a@b.c")
	got, err := st.UserByID(u.ID)
	if err != nil || got.Email != "a@b.c" {
		t.Fatalf("UserByID: %+v %v", got, err)
	}
	_, err = st.UserByEmail("A@B.C")
	if err != nil {
		t.Fatalf("case-insensitive UserByEmail: %v", err)
	}
	_, err = st.CreateUser("a@b.c", "h2", auth.BuyerRole)
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("dup same case must be ErrConflict, got %v", err)
	}
	_, err = st.CreateUser("A@B.C", "h2", auth.BuyerRole)
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("dup other case must be ErrConflict, got %v", err)
	}
	_, err = st.UserByEmail("nope@x")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing e-mail must be ErrNotFound, got %v", err)
	}
	_, err = st.UserByID("00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing id must be ErrNotFound, got %v", err)
	}
	upd, err := st.SetUserRole(u.ID, auth.AdminRole)
	if err != nil || upd.Role != auth.AdminRole {
		t.Fatalf("SetUserRole: %+v %v", upd, err)
	}
	_, err = st.SetUserRole(
		"00000000-0000-0000-0000-000000000000",
		auth.AdminRole,
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SetUserRole missing must be ErrNotFound, got %v", err)
	}
	_, err = st.CreateUser("b@b.c", "h", auth.BuyerRole)
	if err != nil {
		t.Fatal(err)
	}
	users, total := st.ListUsers(1, 20)
	if total != 2 || len(users) != 2 || users[0].Email != "a@b.c" {
		t.Fatalf("ListUsers sorted: %+v total=%d", users, total)
	}
}

func TestPostgresProfile(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	u := mustUser(t, st, "p@x.t")
	got := st.UpdateProfile(u.ID, func(pp *store.Profile) {
		pp.FullName = "Zed"
		pp.Birthdate = "2000-01-01"
		pp.AgeVerified = true
	})
	if got.FullName != "Zed" || got.Birthdate != "2000-01-01" || !got.AgeVerified {
		t.Fatalf("UpdateProfile: %+v", got)
	}
	// Durability: re-read from DB rows.
	reread := st.ProfileOf(u.ID)
	if reread.FullName != "Zed" || reread.Birthdate != "2000-01-01" || !reread.AgeVerified {
		t.Fatalf("ProfileOf after write: %+v", reread)
	}
	if ghost := st.ProfileOf("00000000-0000-0000-0000-000000000000"); ghost.UserID == "" {
		t.Fatal("ghost profile must carry the id")
	}
	st.MarkUserAgeVerified(u.ID)
	if !st.ProfileOf(u.ID).AgeVerified {
		t.Fatal("age must stay verified")
	}
	// Avatar round-trip through avatar_media_id + avatar_url.
	up := st.CreateUpload(
		store.Upload{
			ID:          "",
			OwnerUserID: u.ID,
			ObjectKey:   "a.png",
			ContentType: "image/png",
			SizeBytes:   3,
			Status:      "",
			CreatedAt:   time.Time{},
		},
	)
	st.UpdateProfile(u.ID, func(pp *store.Profile) {
		pp.AvatarMedia = up.ID
		pp.AvatarURL = "/v1/uploads/" + up.ID + "/blob"
	})
	av := st.ProfileOf(u.ID)
	if av.AvatarMedia != up.ID || av.AvatarURL != "/v1/uploads/"+up.ID+"/blob" {
		t.Fatalf("avatar round-trip: %+v", av)
	}
}

func TestPostgresAddresses(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	u := mustUser(t, st, "ad@x.t")
	a1 := st.AddAddress(
		store.Address{
			ID: "", UserID: u.ID, Label: "h", Line: "L1", City: "Moscow", Postal: "",
			IsDefault: true,
		},
	)
	a2 := st.AddAddress(store.Address{
		ID: "", UserID: u.ID, Label: "w", Line: "L2", City: "", Postal: "",
		IsDefault: false,
	})
	if a1.ID == "" || a2.ID == "" {
		t.Fatal("addresses need ids")
	}
	if addrs := st.AddressesOf(u.ID); len(addrs) != 2 {
		t.Fatalf("expected 2 addresses, got %d", len(addrs))
	} else if addrs[0].Line != "L1" || !addrs[0].IsDefault || addrs[0].City != "Moscow" {
		t.Fatalf("address fields: %+v", addrs[0])
	}
	if !st.DeleteAddress(u.ID, a1.ID) {
		t.Fatal("delete must succeed")
	}
	if st.DeleteAddress(u.ID, "00000000-0000-0000-0000-000000000000") {
		t.Fatal("delete of missing must be false")
	}
	if st.DeleteAddress("00000000-0000-0000-0000-000000000000", a2.ID) {
		t.Fatal("delete of other user must be false")
	}
	if addrs := st.AddressesOf(u.ID); len(addrs) != 1 {
		t.Fatalf("expected 1 address left, got %d", len(addrs))
	}
}

func TestPostgresUploadLifecycle(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	u := mustUser(t, st, "up@x.t")
	up := st.CreateUpload(
		store.Upload{
			ID: "", OwnerUserID: u.ID, ObjectKey: "k", ContentType: "image/png",
			SizeBytes: 5, Status: "", CreatedAt: time.Time{},
		},
	)
	if up.Status != "pending" || up.ID == "" {
		t.Fatalf("CreateUpload: %+v", up)
	}
	// Filenames are not unique keys: a second upload of "k" must succeed.
	dup := st.CreateUpload(
		store.Upload{
			ID: "", OwnerUserID: u.ID, ObjectKey: "k", ContentType: "image/png",
			SizeBytes: 5, Status: "", CreatedAt: time.Time{},
		},
	)
	if dup.ID == "" || dup.ID == up.ID {
		t.Fatalf("duplicate filename rejected: %+v", dup)
	}
	_, err := st.UploadByID("00000000-0000-0000-0000-000000000000")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing upload must be ErrNotFound, got %v", err)
	}
	_, err = st.ConfirmUpload(up.ID)
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("confirm without bytes must be ErrConflict, got %v", err)
	}
	_, err = st.UploadBlob(up.ID)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("blob without bytes must be ErrNotFound, got %v", err)
	}
	err = st.PutUploadBlob(
		"00000000-0000-0000-0000-000000000000",
		[]byte{1},
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("put to missing must be ErrNotFound, got %v", err)
	}
	err = st.PutUploadBlob(up.ID, []byte{1, 2, 3, 4, 5})
	if err != nil {
		t.Fatalf("PutUploadBlob: %v", err)
	}
	c, err := st.ConfirmUpload(up.ID)
	if err != nil || c.Status != "confirmed" {
		t.Fatalf("confirm: %+v %v", c, err)
	}
	blob, err := st.UploadBlob(up.ID)
	if err != nil || len(blob) != 5 || blob[0] != 1 || blob[4] != 5 {
		t.Fatalf("blob round-trip: %v %v", blob, err)
	}
	_, err = st.ConfirmUpload(
		"00000000-0000-0000-0000-000000000000",
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("confirm missing must be ErrNotFound, got %v", err)
	}
	if !st.DeleteUpload(up.ID) || st.DeleteUpload(up.ID) {
		t.Fatal("delete semantics wrong")
	}
	_, err = st.UploadByID(up.ID)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted upload must be ErrNotFound, got %v", err)
	}
}

func TestPostgresSeedIdempotency(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	a1 := st.SeedAdmin("admin@x.t", "h")
	if a1.Role != auth.AdminRole {
		t.Fatalf("role=%q", a1.RoleString())
	}
	if a2 := st.SeedAdmin("admin@x.t", "h2"); a2.ID != a1.ID {
		t.Fatal("second SeedAdmin created a duplicate")
	}
	got, err := st.UserByEmail("admin@x.t")
	if err != nil || got.ID != a1.ID {
		t.Fatalf("seeded admin not retrievable: %v", err)
	}
	s1 := st.SeedProduct(
		store.Product{
			ID: "", SKU: "W-1", Name: "Red", Description: "", Kind: "wine", Brand: "",
			AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "", Tags: []string{"dry"}, PhotoURLs: []string{"/img/wine.jpg"},
			InStock: false, CreatedAt: time.Time{},
		},
	)
	s2 := st.SeedProduct(store.Product{
		ID: "", SKU: "W-1", Name: "Red2", Description: "", Kind: "wine", Brand: "",
		AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 200,
		Currency: "", Tags: nil, PhotoURLs: nil, InStock: false, CreatedAt: time.Time{},
	})
	if s1.ID != s2.ID {
		t.Fatal("SeedProduct must skip duplicate SKU")
	}
	_, err = st.CreateProduct(
		store.Product{
			ID: "", SKU: "W-1", Name: "Dup", Description: "", Kind: "wine", Brand: "",
			AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 0,
			Currency: "", Tags: nil, PhotoURLs: nil, InStock: false, CreatedAt: time.Time{},
		},
	)
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("dup SKU must be ErrConflict, got %v", err)
	}
	n1 := st.SeedCatalog()
	if n1 != 500 {
		t.Fatalf("SeedCatalog first pass = %d, want 500", n1)
	}
	if n2 := st.SeedCatalog(); n2 != 0 {
		t.Fatalf("SeedCatalog second pass = %d, want 0", n2)
	}
	if all, total := st.ListProducts(
		store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		},
		1,
		1000,
	); total < 501 ||
		len(all) != total {
		t.Fatalf("catalog total=%d len=%d", total, len(all))
	}
	u1 := st.SeedUsers("ah", "bh")
	if u1 == 0 {
		t.Fatal("SeedUsers first pass added nothing")
	}
	if u2 := st.SeedUsers("ah", "bh"); u2 != 0 {
		t.Fatalf("SeedUsers second pass = %d, want 0", u2)
	}
}

func TestPostgresProductsFilters(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	p1 := st.SeedProduct(
		store.Product{
			ID: "", SKU: "A", Name: "X", Description: "", Kind: "wine", Brand: "B1",
			AbvBp: 1000, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "", Tags: nil, PhotoURLs: nil, InStock: false, CreatedAt: time.Time{},
		},
	)
	_ = p1
	st.SeedProduct(
		store.Product{
			ID: "", SKU: "B", Name: "Y", Description: "", Kind: "beer", Brand: "B1",
			AbvBp: 500, VolumeMl: 0, VintageYear: 0, PriceMinor: 500,
			Currency: "", Tags: nil, PhotoURLs: nil, InStock: false, CreatedAt: time.Time{},
		},
	)
	_, err := st.ProductByID(
		"00000000-0000-0000-0000-000000000000",
	)
	if !errors.Is(
		err,
		store.ErrNotFound,
	) {
		t.Fatalf("missing product must be ErrNotFound, got %v", err)
	}
	_, err = st.UpdateProduct(
		"00000000-0000-0000-0000-000000000000",
		func(*store.Product) {},
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("update missing must be ErrNotFound, got %v", err)
	}
	upd, err := st.UpdateProduct(p1.ID, func(p *store.Product) { p.Name = "X2" })
	if err != nil || upd.Name != "X2" {
		t.Fatalf("update: %+v %v", upd, err)
	}
	reread, err := st.ProductByID(p1.ID)
	if err != nil || reread.Name != "X2" {
		t.Fatalf("update not durable: %+v %v", reread, err)
	}
	//nolint:dupl
	cases := []struct {
		name string
		f    store.ProductFilter
		want int
	}{
		{"kind", store.ProductFilter{
			Kind: "WINE", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, 1},
		{"brand", store.ProductFilter{
			Kind: "", Brand: "b1", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, 2},
		{"minprice", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 400, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: true, HasMax: false,
		}, 1},
		{"maxprice", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 200, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: true,
		}, 1},
		{"minabv", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 900, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, 1},
		{"maxabv", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 600,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, 1},
		{"query", store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "y", HasMin: false, HasMax: false,
		}, 1},
	}
	for _, c := range cases {
		items, total := st.ListProducts(c.f, 1, 20)
		if total != c.want || len(items) != c.want {
			t.Fatalf("%s: got %d/%d want %d", c.name, len(items), total, c.want)
		}
	}
	if items, _ := st.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 9, 20); len(items) != 0 {
		t.Fatal("page overflow must be empty")
	}
	if items, _ := st.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 0, 0); len(items) != 2 {
		t.Fatalf("zero page defaults: %d", len(items))
	}
}

func TestPostgresOrderPayment(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	u := mustUser(t, st, "ord@x.t")
	shopID := mustPickShop(t, st, u.ID)
	// Seed rule deals 3-12 units per product x shop cell (FNV-1a32 mod 10),
	// but this test pays for 3 units and later orders 1+1 more against
	// live stock - a roll of 3 starves the tail (ErrInsufficientStock).
	// Draw products until one holds >=5 at the picked shop, so the outcome
	// is deterministic; every assertion below is unchanged.
	var pr store.Product
	for i := 0; i < 50 && pr.ID == ""; i++ {
		cand := mustProduct(t, st, fmt.Sprintf("ORD-1-%d", i))
		if st.StockOf(cand.ID, shopID) >= 5 {
			pr = cand
		}
	}
	if pr.ID == "" {
		t.Fatal("no product with ample seed stock after 50 draws")
	}
	err := st.ReplaceCart(
		u.ID,
		[]store.CartLine{{ProductID: "00000000-0000-0000-0000-000000000000", Qty: 1}},
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown product must be ErrNotFound, got %v", err)
	}
	err = st.ReplaceCart(
		u.ID,
		[]store.CartLine{{ProductID: pr.ID, Qty: 0}},
	)
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("qty 0 must be ErrConflict, got %v", err)
	}
	_, err = st.CreateOrderFromCart(u.ID, "s")
	if !errors.Is(err, store.ErrEmptyCart) {
		t.Fatalf("empty cart must be ErrEmptyCart, got %v", err)
	}
	slot := "10:00–12:00"
	err = st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 3}})
	if err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateOrderFromCart(u.ID, slot)
	if err != nil {
		t.Fatalf("CreateOrderFromCart: %v", err)
	}
	if o.TotalMinor != 3000 || o.Currency != "RUB" || o.Status != "created" {
		t.Fatalf("order: %+v", o)
	}
	if cart := st.CartOf(u.ID); len(cart) != 1 {
		t.Fatal("cart must survive order creation")
	}
	err = st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateOrderFromCart(u.ID, slot)
	if !errors.Is(err, store.ErrSlotBusy) {
		t.Fatalf("second order on slot must be ErrSlotBusy, got %v", err)
	}
	_, err = st.CancelOrder("other", o.ID)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("other user cancel must be ErrNotFound, got %v", err)
	}
	cancelledPayment, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatalf("create payment before cancellation: %v", err)
	}
	stockBeforeCancel := st.StockOf(pr.ID, shopID)
	_, err = st.CancelOrder(u.ID, o.ID)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	err = st.MarkPaymentSucceeded(cancelledPayment.ID, "late")
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("late payment must conflict: %v", err)
	}
	if stock := st.StockOf(pr.ID, shopID); stock != stockBeforeCancel {
		t.Fatalf("late payment changed stock: %d != %d", stock, stockBeforeCancel)
	}
	cancelled, err := st.OrderByID(o.ID)
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancelled order after late payment: %+v, %v", cancelled, err)
	}
	pending, err := st.PaymentByID(cancelledPayment.ID)
	if err != nil || pending.Status != "pending" {
		t.Fatalf("payment after late callback: %+v, %v", pending, err)
	}
	err = st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	newOrder, err := st.CreateOrderFromCart(u.ID, slot)
	if err != nil {
		t.Fatalf("create after cancel must succeed: %v", err)
	}
	_, err = st.CreatePayment(
		"00000000-0000-0000-0000-000000000000",
		1,
		"RUB",
		"x",
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("payment for missing order must be ErrNotFound, got %v", err)
	}
	pay, err := st.CreatePayment(newOrder.ID, newOrder.TotalMinor, newOrder.Currency, "stub")
	if err != nil {
		t.Fatalf("CreatePayment: %v", err)
	}
	pay2, _ := st.CreatePayment(newOrder.ID, newOrder.TotalMinor, newOrder.Currency, "stub")
	if pay.ID != pay2.ID {
		t.Fatal("duplicate payment must be idempotent")
	}
	err = st.MarkPaymentSucceeded(
		"00000000-0000-0000-0000-000000000000",
		"x",
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("mark missing must be ErrNotFound, got %v", err)
	}
	err = st.MarkPaymentSucceeded(pay.ID, "ext-1")
	if err != nil {
		t.Fatalf("MarkPaymentSucceeded: %v", err)
	}
	got, _ := st.OrderByID(newOrder.ID)
	if got.Status != "paid" {
		t.Fatalf("Status = %q", got.Status)
	}
	st.NotePaymentSucceeded(newOrder.ID)
	if len(st.CartOf(u.ID)) != 0 {
		t.Fatal("cart must be cleared after payment")
	}
	st.NotePaymentSucceeded(newOrder.ID) // idempotent no-op
	st.NotePaymentSucceeded("00000000-0000-0000-0000-000000000000")

	// Refunds: full, double-refund conflict, partial.
	err = st.MarkPaymentRefunded(
		"00000000-0000-0000-0000-000000000000",
		0,
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("refund missing must be ErrNotFound, got %v", err)
	}
	err = st.MarkPaymentRefunded(pay.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := st.PaymentByID(pay.ID); got.Status != "refunded" {
		t.Fatalf("status=%q", got.Status)
	}
	err = st.MarkPaymentRefunded(pay.ID, 5)
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("second refund must be ErrConflict, got %v", err)
	}
	_, err = st.PaymentByID(
		"00000000-0000-0000-0000-000000000000",
	)
	if !errors.Is(
		err,
		store.ErrNotFound,
	) {
		t.Fatalf("payment missing must be ErrNotFound, got %v", err)
	}
	_, err = st.PaymentByOrder(
		"00000000-0000-0000-0000-000000000000",
	)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("payment by missing order must be ErrNotFound, got %v", err)
	}
	o3maker := func(qty int, slot string) store.Order {
		err := st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: qty}})
		if err != nil {
			t.Fatal(err)
		}
		o, err := st.CreateOrderFromCart(u.ID, slot)
		if err != nil {
			t.Fatal(err)
		}

		return o
	}
	o3 := o3maker(1, "s3")
	pay3, err := st.CreatePayment(o3.ID, o3.TotalMinor, o3.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentSucceeded(pay3.ID, "ext-3")
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentRefunded(pay3.ID, o3.TotalMinor)
	if err != nil {
		t.Fatal(err)
	}
	if got3, _ := st.PaymentByID(pay3.ID); got3.Status != "refunded" {
		t.Fatalf("full refund status=%q", got3.Status)
	}
	o4 := o3maker(1, "s4")
	pay4, err := st.CreatePayment(o4.ID, o4.TotalMinor, o4.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentSucceeded(pay4.ID, "ext-4")
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentRefunded(pay4.ID, 40)
	if err != nil {
		t.Fatal(err)
	}
	if got4, _ := st.PaymentByID(pay4.ID); got4.Status != "partially_refunded" {
		t.Fatalf("partial refund status=%q", got4.Status)
	}
	if len(st.OrdersOf("nobody")) != 0 {
		t.Fatal("expected no orders")
	}
	if orders := st.OrdersOf(u.ID); len(orders) != 4 {
		t.Fatalf("OrdersOf = %d, want 4", len(orders))
	}
	if st.SuggestSlot("18:00–20:00") != "10:00–12:00" {
		t.Fatal("SuggestSlot wrap wrong")
	}
}

func TestPostgresDeleteUserKeepsHistory(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	u := mustUser(t, st, "del@x.t")
	st.UpdateProfile(u.ID, func(pp *store.Profile) { pp.FullName = "Gone" })
	st.AddAddress(
		store.Address{
			UserID:    u.ID,
			Label:     "home",
			Line:      "A",
			ID:        "",
			City:      "",
			Postal:    "",
			IsDefault: false,
		},
	)
	pr := mustProduct(t, st, "DEL-1")
	mustPickShop(t, st, u.ID)
	err := st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateOrderFromCart(u.ID, "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	err = st.DeleteUser(u.ID)
	if err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	_, err = st.UserByID(u.ID)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UserByID must 404, got %v", err)
	}
	if len(st.CartOf(u.ID)) != 0 {
		t.Fatal("cart must be gone")
	}
	_, err = st.OrderByID(o.ID)
	if err != nil {
		t.Fatalf("order history must survive: %v", err)
	}
	if len(st.OrdersOf(u.ID)) != 1 {
		t.Fatal("OrdersOf must still list the order")
	}
	err = st.DeleteUser(u.ID)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete must 404, got %v", err)
	}
	// E-mail is reusable after deletion (Memory frees the index).
	_, err = st.CreateUser("del@x.t", "h", auth.BuyerRole)
	if err != nil {
		t.Fatalf("re-register must succeed: %v", err)
	}
}

func TestPostgresSeededServing(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	if n := st.SeedCatalog(); n != 500 {
		t.Fatalf("SeedCatalog = %d, want 500", n)
	}
	// Curated gateway seeds.
	st.SeedProduct(
		store.Product{
			ID: "", SKU: "WINE-001", Name: "Dry Red Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 129900,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	if n := st.SeedUsers("h-admin", "h-buyer"); n != 20 {
		t.Fatalf("SeedUsers = %d, want 20", n)
	}
	// Seeding the admin again must return the existing roster row.
	st.SeedAdmin("admin@alkogoose.local", "h-admin")
	// Catalog serves seeded rows from DB.
	all, total := st.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 1, 1000)
	if total < 501 {
		t.Fatalf("catalog total=%d", total)
	}
	found := false
	for _, pr := range all {
		if pr.SKU == "WINE-001" && pr.Name == "Dry Red Wine" {
			found = true
		}
	}
	if !found {
		t.Fatal("WINE-001 not served from DB")
	}
	// Login reads the buyer row from DB.
	buyer, err := st.UserByEmail("ivan.petrov@example.com")
	if err != nil || buyer.Role != auth.BuyerRole {
		t.Fatalf("seeded buyer login: %+v %v", buyer, err)
	}
	if p := st.ProfileOf(buyer.ID); p.FullName == "" || !p.AgeVerified {
		t.Fatalf("seeded buyer profile: %+v", p)
	}
	if addrs := st.AddressesOf(buyer.ID); len(addrs) != 1 || addrs[0].City != "Moscow" {
		t.Fatalf("seeded buyer address: %+v", addrs)
	}
	// Occasions + feedback parity.
	if len(st.ListOccasions()) != 3 {
		t.Fatal("expected 3 occasions")
	}
	st.RecordFeedback(
		store.Feedback{RequestID: "r", ProductID: all[0].ID, Rating: 5, UserID: buyer.ID},
	)
	if fbs := st.Feedbacks(); len(fbs) != 1 || fbs[0].RequestID != "r" || fbs[0].Rating != 5 {
		t.Fatalf("feedback round-trip: %+v", fbs)
	}
	st.ClearCart(buyer.ID)
}

// Finding 1 (Postgres twin): payment clears the cart lines but keeps the
// picked shop, matching Memory. Skips without a DB like the rest.
func TestPostgresNotePaymentSucceededKeepsShopPick(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	_, userID := pgSeedShopFixtures(t, st, "payshop-pg@x.t", "PAY-SHOP-PG", 1)
	shops := st.ListShops()
	o, err := st.CreateOrderFromCart(userID, "")
	if err != nil {
		t.Fatal(err)
	}
	pay, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentSucceeded(pay.ID, "ext")
	if err != nil {
		t.Fatal(err)
	}
	st.NotePaymentSucceeded(o.ID)
	if got := st.CartOf(userID); len(got) != 0 {
		t.Fatalf("cart = %+v, want cleared after payment", got)
	}
	if got := st.CartShopOf(userID); got != shops[0].ID {
		t.Fatalf("cart shop = %q, want picked shop %q kept after payment", got, shops[0].ID)
	}
}

// Finding 2 (Postgres twin): the same pickup window at another shop must
// not conflict, while the same shop still blocks it.
func TestPostgresSlotBusyScopedByShop(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	st.SeedShops()
	shops := st.ListShops()
	pr := mustProduct(t, st, "SLOT-SHOP-PG")
	slot := "10:00–12:00"
	u1 := mustUser(t, st, "slots1-pg@x.t")
	u2 := mustUser(t, st, "slots2-pg@x.t")
	err := st.SetCartShop(u1.ID, shops[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	err = st.ReplaceCart(u1.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	err = st.SetCartShop(u2.ID, shops[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	err = st.ReplaceCart(u2.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateOrderFromCart(u1.ID, slot)
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	_, err = st.CreateOrderFromCart(u2.ID, slot)
	if err != nil {
		t.Fatalf("same slot at another shop must not be busy, got %v", err)
	}
	err = st.ReplaceCart(u1.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateOrderFromCart(u1.ID, slot)
	if !errors.Is(err, store.ErrSlotBusy) {
		t.Fatalf("second create at the same shop = %v, want ErrSlotBusy", err)
	}
}

// Finding 3 (Postgres twin): recreating with the cart picked to another
// shop than the unpayable order's is rejected with ErrShopConflict.
func TestPostgresRecreateCrossShopConflict(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	st.SeedShops()
	shops := st.ListShops()
	shopA, shopB := shops[0].ID, shops[1].ID
	pr := mustProduct(t, st, "REC-SHOP-PG")
	have := st.StockOf(pr.ID, shopA)
	drainer := mustUser(t, st, "recshop-drain-pg@x.t")
	err := st.SetCartShop(drainer.ID, shopA)
	if err != nil {
		t.Fatal(err)
	}
	err = st.ReplaceCart(
		drainer.ID,
		[]store.CartLine{{ProductID: pr.ID, Qty: have - 1}},
	)
	if err != nil {
		t.Fatal(err)
	}
	drainOrder, err := st.CreateOrderFromCart(drainer.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	drainPay, err := st.CreatePayment(
		drainOrder.ID,
		drainOrder.TotalMinor,
		drainOrder.Currency,
		"stub",
	)
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentSucceeded(drainPay.ID, "ext")
	if err != nil {
		t.Fatal(err)
	}
	loser := mustUser(t, st, "recshop-loser-pg@x.t")
	err = st.SetCartShop(loser.ID, shopA)
	if err != nil {
		t.Fatal(err)
	}
	err = st.ReplaceCart(loser.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateOrderFromCart(loser.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	winner := mustUser(t, st, "recshop-winner-pg@x.t")
	err = st.SetCartShop(winner.ID, shopA)
	if err != nil {
		t.Fatal(err)
	}
	err = st.ReplaceCart(winner.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	winnerOrder, err := st.CreateOrderFromCart(winner.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	winnerPay, err := st.CreatePayment(
		winnerOrder.ID,
		winnerOrder.TotalMinor,
		winnerOrder.Currency,
		"stub",
	)
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentSucceeded(winnerPay.ID, "ext")
	if err != nil {
		t.Fatal(err)
	}
	pay, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentSucceeded(pay.ID, "ext")
	lerr, _ := errors.AsType[*store.InsufficientStockError](err)
	if lerr == nil {
		t.Fatalf("lost race = %v, want *InsufficientStockError", err)
	}
	err = st.SetCartShop(loser.ID, shopB)
	if err != nil {
		t.Fatal(err)
	}
	err = st.ReplaceCart(loser.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.RecreateOrder(loser.ID, o.ID, "")
	if !errors.Is(err, store.ErrShopConflict) {
		t.Fatalf("recreate across shops = %v, want ErrShopConflict", err)
	}
}
