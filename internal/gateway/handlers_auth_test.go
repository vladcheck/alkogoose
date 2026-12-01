package gateway

import (
	"net/http"
	"testing"
	"time"
)

func TestRegisterAgeGate(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	adultBirth := time.Now().UTC().AddDate(-20, 0, 0).Format("2006-01-02")
	minorBirth := time.Now().UTC().AddDate(-17, 0, 0).Format("2006-01-02")

	reg := func(email, name, birth string) int {
		return doReq(t, s, http.MethodPost, "/v1/auth/register", "", map[string]string{
			"email": email, "password": "secret123",
			"full_name": name, "birthdate": birth,
		}).Code
	}

	if c := reg("minor@x.t", "Minor Buyer", minorBirth); c != http.StatusUnprocessableEntity {
		t.Fatalf("underage code=%d, want 422", c)
	}
	if _, err := s.Store.UserByEmail("minor@x.t"); err == nil {
		t.Fatal("underage user must not be created")
	}
	if c := reg("nodate@x.t", "No Date", "not-a-date"); c != http.StatusBadRequest {
		t.Fatalf("bad birthdate code=%d, want 400", c)
	}

	if c := reg("adult@x.t", "Adult Buyer", adultBirth); c != http.StatusCreated {
		t.Fatalf("adult code=%d, want 201", c)
	}
	u, err := s.Store.UserByEmail("adult@x.t")
	if err != nil {
		t.Fatalf("adult user missing: %v", err)
	}
	p := s.Store.ProfileOf(u.ID)
	if p.FullName != "Adult Buyer" || p.Birthdate != adultBirth || !p.AgeVerified {
		t.Fatalf("profile not stored: %+v", p)
	}
}
