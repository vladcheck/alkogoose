package gateway

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) handleUploadCreate(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	var body struct {
		Filename    string `json:"filename"`
		ContentType string `json:"content_type"`
		SizeBytes   int64  `json:"size_bytes"`
	}
	err := decodeJSON(
		r,
		&body,
	)
	if err != nil || body.Filename == "" || body.ContentType == "" ||
		body.SizeBytes < 1 {
		writeErr(
			w,
			http.StatusBadRequest,
			"bad_request",
			"filename, content_type and size_bytes >= 1 required",
		)

		return
	}
	const maxUploadBytes = 5 << 20 // 5 MiB
	if body.SizeBytes > maxUploadBytes {
		writeErr(
			w,
			http.StatusRequestEntityTooLarge,
			"payload_too_large",
			"size_bytes exceeds 5 MiB limit",
		)

		return
	}
	switch body.ContentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif", "image/avif":
	default:
		writeErr(
			w,
			http.StatusBadRequest,
			"bad_request",
			"content_type must be an image (jpeg/png/webp/gif/avif)",
		)

		return
	}
	up := s.Store.CreateUpload(store.Upload{
		ID: "", OwnerUserID: u.ID, ObjectKey: body.Filename,
		ContentType: body.ContentType, SizeBytes: body.SizeBytes,
		Status: "", CreatedAt: time.Time{},
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"upload_id":  up.ID,
		"upload_url": "/v1/uploads/" + up.ID + "/blob",
		"expires_at": up.CreatedAt.AddDate(0, 0, 1).Format("2006-01-02T15:04:05Z07:00"),
	})
}

func (s *Server) handleUploadDelete(w http.ResponseWriter, r *http.Request) {
	if _, ok := currentUser(s, r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	if !s.Store.DeleteUpload(r.PathValue("id")) {
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")

		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUploadConfirm(w http.ResponseWriter, r *http.Request) {
	if _, ok := currentUser(s, r); !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	up, err := s.Store.ConfirmUpload(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeErr(
				w,
				http.StatusConflict,
				"conflict",
				"upload has no stored bytes; PUT blob bytes first",
			)

			return
		}
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")

		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"media_id": up.ID,
		"url":      "/v1/uploads/" + up.ID + "/blob",
	})
}

func (s *Server) handleUploadBlobPut(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	id := r.PathValue("id")
	up, err := s.Store.UploadByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")

		return
	}
	if up.OwnerUserID != u.ID {
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")

		return
	}
	if !checkBlobContentType(w, r, up.ContentType) {
		return
	}
	data, ok := readUploadBody(w, r)
	if !ok {
		return
	}
	err = s.Store.PutUploadBlob(id, data)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")

		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"media_id": up.ID,
		"url":      "/v1/uploads/" + up.ID + "/blob",
	})
}

// checkBlobContentType rejects non-image payloads and type mismatches.
func checkBlobContentType(w http.ResponseWriter, r *http.Request, want string) bool {
	ct, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	ct = strings.TrimSpace(ct)
	switch ct {
	case "image/jpeg", "image/png", "image/webp", "image/gif", "image/avif":
	default:
		writeErr(
			w,
			http.StatusBadRequest,
			"bad_request",
			"content-type must be an image (jpeg/png/webp/gif/avif)",
		)

		return false
	}
	if ct != want {
		writeErr(
			w,
			http.StatusBadRequest,
			"bad_request",
			"content-type does not match the created upload",
		)

		return false
	}

	return true
}

// readUploadBody reads the image payload within the 5 MiB limit.
func readUploadBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	const maxUploadBytes = 5 << 20 // 5 MiB
	data, err := io.ReadAll(io.LimitReader(r.Body, maxUploadBytes+1))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "cannot read request body")

		return nil, false
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "empty body")

		return nil, false
	}
	if len(data) > maxUploadBytes {
		writeErr(
			w,
			http.StatusRequestEntityTooLarge,
			"payload_too_large",
			"body exceeds 5 MiB limit",
		)

		return nil, false
	}

	return data, true
}

// imageContentTypes is the allowlist enforced at upload creation; reused
// when serving blobs so a stored value can never become a header injection.
//
//nolint:gochecknoglobals // mime types
var imageContentTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
	"image/gif":  true,
	"image/avif": true,
}

func (s *Server) handleUploadBlobGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	up, err := s.Store.UploadByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")

		return
	}
	data, err := s.Store.UploadBlob(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "upload not found")

		return
	}
	if imageContentTypes[up.ContentType] {
		w.Header().Set("Content-Type", up.ContentType)
	}
	w.WriteHeader(http.StatusOK)
	// Client may disconnect mid-stream; nothing useful to do.
	_, _ = io.Copy(w, bytes.NewReader(data))
}
