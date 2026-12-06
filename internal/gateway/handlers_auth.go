package gateway

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) issueTokens(w http.ResponseWriter, code int, u store.User) {
	roles := []auth.UserRole{roleOf(u)}
	access, err := s.Auth.SignAccess(u.ID, roles)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "token signing failed")

		return
	}
	refresh, err := s.Auth.NewRefresh(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "refresh minting failed")

		return
	}
	writeJSON(w, code, map[string]any{
		"user":          toUserView(u),
		"access_token":  access,
		"refresh_token": refresh,
	})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		FullName  string `json:"full_name"`
		Birthdate string `json:"birthdate"`
	}
	err := decodeJSON(r, &body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

		return
	}
	if status, code, msg, bad := registerValidationError(
		body.Email,
		body.Password,
		body.FullName,
		body.Birthdate,
		time.Now().UTC(),
	); bad {
		writeErr(w, status, code, msg)

		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "hashing failed")

		return
	}
	u, err := s.Store.CreateUser(body.Email, hash, auth.BuyerRole)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusBadRequest, "email_taken", "email already registered")

		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "registration failed")

		return
	}
	s.finishRegister(w, u, body.FullName, body.Birthdate)
}

// registerBadRequestCode is the error code for invalid registration input.
const registerBadRequestCode = "bad_request"

// registerValidationError checks the human-supplied fields before any hashing
// or storage; it returns the error response triple when invalid.
func registerValidationError(
	email, password, fullName, birthdate string,
	now time.Time,
) (int, string, string, bool) {
	if !strings.Contains(email, "@") || len(password) < 8 {
		return http.StatusBadRequest, registerBadRequestCode, "email must contain @ and password >= 8 chars", true
	}
	if strings.TrimSpace(fullName) == "" {
		return http.StatusBadRequest, registerBadRequestCode, "full_name is required", true
	}
	adult, valid := isAdult(birthdate, now)
	if !valid {
		return http.StatusBadRequest, registerBadRequestCode, "birthdate must be a YYYY-MM-DD date", true
	}
	if !adult {
		return http.StatusUnprocessableEntity, "underage", "registration requires age 18 or older", true
	}

	return 0, "", "", false
}

// finishRegister stores the verified profile fields and issues session tokens.
func (s *Server) finishRegister(w http.ResponseWriter, u store.User, fullName, birthdate string) {
	s.Store.UpdateProfile(u.ID, func(p *store.Profile) {
		p.FullName = strings.TrimSpace(fullName)
		p.Birthdate = birthdate
		p.AgeVerified = true
	})
	s.issueTokens(w, http.StatusCreated, u)
}

// isAdult reports whether birth (YYYY-MM-DD) is at least 18 years before now.
// The second return is false when birth is not a valid calendar date.
func isAdult(birth string, now time.Time) (bool, bool) {
	d, err := time.Parse("2006-01-02", birth)
	if err != nil {
		return false, false
	}
	cutoff := time.Date(now.Year()-18, now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	return !d.After(cutoff), true
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	err := decodeJSON(r, &body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

		return
	}
	u, err := s.Store.UserByEmail(body.Email)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")

		return
	}
	err = auth.CheckPassword(u.PasswordHash, body.Password)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid credentials")

		return
	}
	s.issueTokens(w, http.StatusOK, u)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	err := decodeJSON(r, &body)
	if err != nil || body.RefreshToken == "" {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "refresh_token required")

		return
	}
	next, userID, err := s.Auth.RotateRefresh(body.RefreshToken)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or reused refresh token")

		return
	}
	u, err := s.Store.UserByID(userID)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "user not found")

		return
	}
	access, err := s.Auth.SignAccess(u.ID, []auth.UserRole{roleOf(u)})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal", "token signing failed")

		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"access_token": access, "refresh_token": next})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	err := decodeJSON(r, &body)
	if err != nil || body.RefreshToken == "" {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "refresh_token required")

		return
	}
	if _, ok := s.Auth.RefreshUserID(body.RefreshToken); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "unknown refresh token")

		return
	}
	s.Auth.RevokeRefresh(body.RefreshToken)
	w.WriteHeader(http.StatusNoContent)
}
