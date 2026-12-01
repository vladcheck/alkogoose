package gateway

import (
	"net/http"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func currentUser(s *Server, r *http.Request) (store.User, bool) {
	c, ok := auth.FromContext(r.Context())
	if !ok {
		return store.User{
			ID: "", Email: "", PasswordHash: "", Role: auth.BuyerRole, CreatedAt: time.Time{},
		}, false
	}
	u, err := s.Store.UserByID(c.UserID)
	if err != nil {
		return store.User{
			ID: "", Email: "", PasswordHash: "", Role: auth.BuyerRole, CreatedAt: time.Time{},
		}, false
	}

	return u, true
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}

	p := s.Store.ProfileOf(u.ID)
	addrs := s.Store.AddressesOf(u.ID)
	addrViews := make([]map[string]any, 0, len(addrs))
	for _, a := range addrs {
		addrViews = append(addrViews, map[string]any{
			"id": a.ID, "label": a.Label, "line": a.Line, "city": a.City,
			"postal_code": a.Postal, "is_default": a.IsDefault,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": toUserView(u),
		"profile": map[string]any{
			"id": u.ID, "full_name": p.FullName, "birthdate": p.Birthdate,
			"avatar_url": p.AvatarURL, "age_verified": p.AgeVerified,
		},
		"cart":      s.cartView(u.ID),
		"addresses": addrViews,
	})
}

func (s *Server) handleMePatch(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	var body struct {
		FullName      *string `json:"full_name"`
		Birthdate     *string `json:"birthdate"`
		AvatarMediaID *string `json:"avatar_media_id"`
	}
	err := decodeJSON(r, &body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

		return
	}
	p := s.Store.UpdateProfile(u.ID, func(pp *store.Profile) {
		if body.FullName != nil {
			pp.FullName = *body.FullName
		}
		if body.Birthdate != nil {
			pp.Birthdate = *body.Birthdate
		}
		if body.AvatarMediaID != nil {
			pp.AvatarMedia = *body.AvatarMediaID
			pp.AvatarURL = "/v1/uploads/" + *body.AvatarMediaID + "/blob"
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"id": u.ID, "full_name": p.FullName, "birthdate": p.Birthdate,
		"avatar_url": p.AvatarURL, "age_verified": p.AgeVerified,
	})
}

func (s *Server) handleAddrAdd(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	var body struct {
		Label      string `json:"label"`
		Line       string `json:"line"`
		City       string `json:"city"`
		PostalCode string `json:"postal_code"`
		IsDefault  bool   `json:"is_default"`
	}
	err := decodeJSON(r, &body)
	if err != nil || body.Label == "" || body.Line == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "label and line are required")

		return
	}
	a := s.Store.AddAddress(store.Address{
		ID: "", UserID: u.ID, Label: body.Label, Line: body.Line,
		City: body.City, Postal: body.PostalCode, IsDefault: body.IsDefault,
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": a.ID, "label": a.Label, "line": a.Line, "city": a.City,
		"postal_code": a.Postal, "is_default": a.IsDefault,
	})
}

func (s *Server) handleAddrDel(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	if !s.Store.DeleteAddress(u.ID, r.PathValue("id")) {
		writeErr(w, http.StatusNotFound, "not_found", "address not found")

		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMeDelete(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	err := s.Store.DeleteUser(u.ID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "user not found")

		return
	}
	s.Auth.RevokeUser(u.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUserPublic(w http.ResponseWriter, r *http.Request) {
	target, err := s.Store.UserByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "user not found")

		return
	}
	p := s.Store.ProfileOf(target.ID)
	name := p.FullName
	if name == "" {
		if len(target.ID) >= 8 {
			name = "user_" + target.ID[:8]
		} else {
			name = "user_" + target.ID
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": target.ID, "name": name, "age_verified": p.AgeVerified,
		"created_at": target.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	})
}
