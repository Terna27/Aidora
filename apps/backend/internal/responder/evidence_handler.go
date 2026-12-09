package responder

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Terna27/Aidora/apps/backend/internal/api"
	"github.com/Terna27/Aidora/apps/backend/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const MaxEvidenceBytes = 8 << 20

type EvidenceStore interface {
	Put(ctx context.Context, key, contentType string, body io.ReadSeeker, size int64) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

type evidenceRepository interface {
	EvidenceRequirement(context.Context, string, string, string) (bool, error)
	SaveEvidence(context.Context, string, evidenceUpload) (Evidence, error)
	IsEvidenceOfficer(context.Context, string) (bool, error)
	EvidenceQueue(context.Context, string) ([]Evidence, error)
	ListEvidence(context.Context, string, string) ([]Evidence, error)
	EvidenceFile(context.Context, string, string) (Evidence, error)
	ReviewEvidence(context.Context, string, string, string, string) (Evidence, error)
}

type EvidenceHandler struct {
	repo     evidenceRepository
	store    EvidenceStore
	officers map[string]struct{}
}

func NewEvidenceHandler(repo evidenceRepository, store EvidenceStore, allowlist string) (*EvidenceHandler, error) {
	handler := &EvidenceHandler{repo: repo, store: store, officers: map[string]struct{}{}}
	for _, entry := range strings.Split(allowlist, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		id, err := uuid.Parse(entry)
		if err != nil || id == uuid.Nil {
			return nil, errors.New("invalid verification officer account ID")
		}
		handler.officers[id.String()] = struct{}{}
	}
	return handler, nil
}

func (handler *Handler) ConfigureEvidence(evidence *EvidenceHandler) {
	handler.evidence = evidence
}

func (handler *Handler) RegisterEvidenceRoutes(r chi.Router) {
	r.Post("/api/v1/responders/documents", handler.evidence.upload)
	r.Get("/api/v1/admin/responder-documents", handler.evidence.queue)
	r.Get("/api/v1/admin/responders/{responderId}/evidence", handler.evidence.list)
	r.Get("/api/v1/admin/responder-documents/{documentId}/file", handler.evidence.download)
	r.Post("/api/v1/admin/responder-documents/{documentId}/review", handler.evidence.review)
}

func evidenceResponseError(w http.ResponseWriter, err error) {
	status, code, message := http.StatusInternalServerError, "INTERNAL_ERROR", "The evidence operation could not be confirmed."
	switch {
	case errors.Is(err, ErrEvidenceNotFound):
		status, code, message = http.StatusNotFound, "EVIDENCE_NOT_FOUND", "The evidence or requirement was not found."
	case errors.Is(err, ErrEvidenceForbidden):
		status, code, message = http.StatusForbidden, "EVIDENCE_ACCESS_DENIED", "You are not authorized to perform this evidence operation."
	case errors.Is(err, ErrEvidenceConflict):
		status, code, message = http.StatusConflict, "EVIDENCE_CONFLICT", "An upload is already pending or the document can no longer be reviewed."
	}
	_ = api.WriteError(w, status, code, message, nil)
}

func (handler *EvidenceHandler) actor(w http.ResponseWriter, r *http.Request, officer bool) (string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		_ = api.WriteError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication is required.", nil)
		return "", false
	}
	if handler == nil || handler.store == nil {
		_ = api.WriteError(w, http.StatusServiceUnavailable, "EVIDENCE_STORAGE_UNAVAILABLE", "Document storage is unavailable.", nil)
		return "", false
	}
	if officer {
		if _, designated := handler.officers[principal.UserID]; !designated {
			evidenceResponseError(w, ErrEvidenceForbidden)
			return "", false
		}
		admin, err := handler.repo.IsEvidenceOfficer(r.Context(), principal.UserID)
		if err != nil {
			evidenceResponseError(w, err)
			return "", false
		}
		if !admin {
			evidenceResponseError(w, ErrEvidenceForbidden)
			return "", false
		}
	}
	return principal.UserID, true
}

func invalidEvidence(w http.ResponseWriter, message string) {
	_ = api.WriteError(w, http.StatusBadRequest, "INVALID_EVIDENCE", message, nil)
}

func (handler *EvidenceHandler) upload(w http.ResponseWriter, r *http.Request) {
	owner, ok := handler.actor(w, r, false)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxEvidenceBytes+64<<10)
	if err := r.ParseMultipartForm(MaxEvidenceBytes + 64<<10); err != nil {
		invalidEvidence(w, "Provide a PDF, JPEG or PNG document of up to 8 MiB.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	if len(r.MultipartForm.File) != 1 || len(r.MultipartForm.File["file"]) != 1 {
		invalidEvidence(w, "Submit one document per request.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		invalidEvidence(w, "A document file is required.")
		return
	}
	defer file.Close()
	if header.Size <= 0 || header.Size > MaxEvidenceBytes || utf8.RuneCountInString(header.Filename) > 255 {
		invalidEvidence(w, "The document size or filename is invalid.")
		return
	}
	var prefix [512]byte
	n, err := io.ReadFull(file, prefix[:])
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		invalidEvidence(w, "The document could not be read.")
		return
	}
	contentType := http.DetectContentType(prefix[:n])
	if extensionFor(contentType) == "" {
		invalidEvidence(w, "Only PDF, JPEG and PNG documents are accepted.")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		evidenceResponseError(w, err)
		return
	}

	form := r.MultipartForm.Value
	input := evidenceUpload{
		ResponderType: firstValue(form["responderType"]), RequirementCode: firstValue(form["requirementCode"]),
		StorageKey: "responder-evidence/" + uuid.NewString(), Filename: header.Filename, MIME: contentType, Size: header.Size,
	}
	expiryRequired, err := handler.repo.EvidenceRequirement(r.Context(), owner, input.ResponderType, input.RequirementCode)
	if err != nil {
		evidenceResponseError(w, err)
		return
	}
	if expiry := firstValue(form["expiresAt"]); expiry != "" {
		date, err := time.Parse(time.RFC3339, expiry)
		if err != nil || !date.After(time.Now()) {
			invalidEvidence(w, "Provide a future document expiry date.")
			return
		}
		input.ExpiresAt = &date
	}
	if expiryRequired && input.ExpiresAt == nil {
		invalidEvidence(w, "This requirement needs a document expiry date.")
		return
	}

	if err := handler.store.Put(r.Context(), input.StorageKey, contentType, file, header.Size); err != nil {
		evidenceResponseError(w, err)
		return
	}
	document, err := handler.repo.SaveEvidence(r.Context(), owner, input)
	if err != nil {
		// Delete only when the database definitely refused the insert.
		if errors.Is(err, ErrEvidenceConflict) || errors.Is(err, ErrEvidenceNotFound) {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
			_ = handler.store.Delete(ctx, input.StorageKey)
			cancel()
		}
		evidenceResponseError(w, err)
		return
	}
	_ = api.WriteSuccess(w, http.StatusCreated, document)
}

func firstValue(values []string) string {
	if len(values) != 1 {
		return ""
	}
	return strings.TrimSpace(values[0])
}

func extensionFor(contentType string) string {
	switch contentType {
	case "application/pdf":
		return ".pdf"
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	default:
		return ""
	}
}

func evidenceID(w http.ResponseWriter, r *http.Request, key string) (string, bool) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil || id == uuid.Nil {
		evidenceResponseError(w, ErrEvidenceNotFound)
		return "", false
	}
	return id.String(), true
}

func (handler *EvidenceHandler) list(w http.ResponseWriter, r *http.Request) {
	officer, ok := handler.actor(w, r, true)
	if !ok {
		return
	}
	id, ok := evidenceID(w, r, "responderId")
	if !ok {
		return
	}
	result, err := handler.repo.ListEvidence(r.Context(), officer, id)
	if err != nil {
		evidenceResponseError(w, err)
		return
	}
	_ = api.WriteSuccess(w, http.StatusOK, result)
}

func (handler *EvidenceHandler) queue(w http.ResponseWriter, r *http.Request) {
	officer, ok := handler.actor(w, r, true)
	if !ok {
		return
	}
	result, err := handler.repo.EvidenceQueue(r.Context(), officer)
	if err != nil {
		evidenceResponseError(w, err)
		return
	}
	_ = api.WriteSuccess(w, http.StatusOK, result)
}

func (handler *EvidenceHandler) download(w http.ResponseWriter, r *http.Request) {
	officer, ok := handler.actor(w, r, true)
	if !ok {
		return
	}
	id, ok := evidenceID(w, r, "documentId")
	if !ok {
		return
	}
	document, err := handler.repo.EvidenceFile(r.Context(), officer, id)
	if err != nil {
		evidenceResponseError(w, err)
		return
	}
	extension := extensionFor(document.MIME)
	if extension == "" || document.Size <= 0 || document.Size > MaxEvidenceBytes {
		evidenceResponseError(w, ErrEvidenceNotFound)
		return
	}
	body, err := handler.store.Open(r.Context(), document.StorageKey)
	if err != nil {
		evidenceResponseError(w, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "evidence-" + id + extension}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Content-Length", strconv.FormatInt(document.Size, 10))
	_, _ = io.CopyN(w, body, document.Size)
}

func (handler *EvidenceHandler) review(w http.ResponseWriter, r *http.Request) {
	officer, ok := handler.actor(w, r, true)
	if !ok {
		return
	}
	id, ok := evidenceID(w, r, "documentId")
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	defer r.Body.Close()
	var request struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		invalidEvidence(w, "Provide a valid evidence decision.")
		return
	}
	reason := strings.TrimSpace(request.Reason)
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF ||
		(request.Decision != "approved" && request.Decision != "rejected") ||
		(request.Decision == "rejected" && reason == "") || utf8.RuneCountInString(reason) > 2000 {
		invalidEvidence(w, "Choose approved or rejected. Rejection requires a reason of up to 2,000 characters.")
		return
	}
	result, err := handler.repo.ReviewEvidence(r.Context(), officer, id, request.Decision, reason)
	if err != nil {
		evidenceResponseError(w, err)
		return
	}
	_ = api.WriteSuccess(w, http.StatusOK, result)
}
