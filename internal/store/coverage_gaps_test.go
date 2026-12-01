package store_test

import (
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestSeedAdminIdempotent(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	a1 := s.SeedAdmin("admin@x.t", "h")
	if a1.Role != auth.AdminRole {
		t.Fatalf("role=%q", a1.RoleString())
	}
	a2 := s.SeedAdmin("admin@x.t", "h2")
	if a2.ID != a1.ID {
		t.Fatal("second SeedAdmin created a duplicate")
	}
	got, err := s.UserByEmail("admin@x.t")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != a1.ID {
		t.Fatal("SeedAdmin user not retrievable by email")
	}
}

func TestFeedbacksRoundTrip(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	if n := len(s.Feedbacks()); n != 0 {
		t.Fatalf("initial feedbacks=%d", n)
	}
	s.RecordFeedback(store.Feedback{RequestID: "r1", ProductID: "p1", Rating: 5, UserID: "u1"})
	s.RecordFeedback(store.Feedback{RequestID: "r2", ProductID: "p2", Rating: 1, UserID: "u1"})
	got := s.Feedbacks()
	if len(got) != 2 {
		t.Fatalf("feedbacks=%d", len(got))
	}
	if got[0].RequestID != "r1" || got[0].Rating != 5 || got[1].Rating != 1 {
		t.Fatalf("feedback mismatch: %+v", got)
	}
}
