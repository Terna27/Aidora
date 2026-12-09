package responder

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Terna27/Aidora/apps/backend/internal/auth"
	"github.com/go-chi/chi/v5"
)

const testOfficerID = "19512749-b37b-4575-8734-b61257b94100"
const testDocumentID = "a602173a-acd0-435b-9e91-cf1237910200"

type fakeEvidenceRepository struct {
	evidenceRepository
	admin            bool
	requiresExpiry   bool
	saved            evidenceUpload
	saveError        error
	decision, reason string
}

func (repo *fakeEvidenceRepository) IsEvidenceOfficer(context.Context, string) (bool, error) {
	return repo.admin, nil
}
func (repo *fakeEvidenceRepository) EvidenceRequirement(context.Context, string, string, string) (bool, error) {
	return repo.requiresExpiry, nil
}
func (repo *fakeEvidenceRepository) SaveEvidence(_ context.Context, _ string, input evidenceUpload) (Evidence, error) {
	repo.saved = input
	return Evidence{ID: testDocumentID, Status: "pending", StorageKey: input.StorageKey}, repo.saveError
}
func (repo *fakeEvidenceRepository) ReviewEvidence(_ context.Context, _, _, decision, reason string) (Evidence, error) {
	repo.decision, repo.reason = decision, reason
	return Evidence{ID: testDocumentID, Status: decision}, nil
}

func (repo *fakeEvidenceRepository) EvidenceFile(context.Context, string, string) (Evidence, error) {
	return Evidence{ID: testDocumentID, StorageKey: "private-synthetic-key", MIME: "application/pdf", Size: 9}, nil
}

type fakeEvidenceStore struct {
	put, deleted string
	body         []byte
}

func (store *fakeEvidenceStore) Put(_ context.Context, key, _ string, body io.ReadSeeker, _ int64) error {
	store.put = key
	content, err := io.ReadAll(body)
	store.body = content
	return err
}
func (store *fakeEvidenceStore) Open(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(store.body)), nil
}
func (store *fakeEvidenceStore) Delete(_ context.Context, key string) error {
	store.deleted = key
	return nil
}

func evidenceTestRouter(t *testing.T, repo *fakeEvidenceRepository, store *fakeEvidenceStore) chi.Router {
	t.Helper()
	evidence, err := NewEvidenceHandler(repo, store, testOfficerID)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(nil)
	handler.ConfigureEvidence(evidence)
	router := chi.NewRouter()
	handler.RegisterEvidenceRoutes(router)
	return router
}

func withEvidenceActor(req *http.Request, id string) *http.Request {
	return req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{UserID: id}))
}

func TestEvidenceUploadValidatesAndUsesAnOpaqueKey(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		expiry        bool
		saveError     error
		status        int
	}{
		{"valid PDF", "%PDF-1.4 synthetic fixture", false, nil, 201},
		{"unsupported bytes", "<html>synthetic fixture</html>", false, nil, 400},
		{"missing required expiry", "%PDF-1.4 synthetic fixture", true, nil, 400},
		{"duplicate pending cleans stored object", "%PDF-1.4 synthetic fixture", false, ErrEvidenceConflict, 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeEvidenceRepository{requiresExpiry: tc.expiry, saveError: tc.saveError}
			store := &fakeEvidenceStore{}
			router := evidenceTestRouter(t, repo, store)
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			if err := form.WriteField("responderType", "paramedic"); err != nil {
				t.Fatal(err)
			}
			if err := form.WriteField("requirementCode", "test-requirement"); err != nil {
				t.Fatal(err)
			}
			file, err := form.CreateFormFile("file", "synthetic.pdf")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(file, tc.content); err != nil {
				t.Fatal(err)
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}

			req := httptest.NewRequest(http.MethodPost, "/api/v1/responders/documents", &body)
			req.Header.Set("Content-Type", form.FormDataContentType())
			w := httptest.NewRecorder()
			router.ServeHTTP(w, withEvidenceActor(req, "synthetic-responder"))
			if w.Code != tc.status {
				t.Fatalf("want HTTP %d, got %d", tc.status, w.Code)
			}
			if tc.status == 400 {
				if store.put != "" {
					t.Fatal("invalid document reached object storage")
				}
				return
			}
			if !strings.HasPrefix(store.put, "responder-evidence/") || strings.Contains(store.put, "synthetic") ||
				strings.Contains(w.Body.String(), store.put) || repo.saved.StorageKey != store.put ||
				string(store.body) != tc.content || repo.saved.MIME != "application/pdf" {
				t.Fatal("incorrect private document handling")
			}
			if tc.status == 409 && store.deleted != store.put {
				t.Fatal("rejected upload left a known orphan")
			}
		})
	}
}

func TestEvidenceReviewNeedsBothDesignatedAccountAndCurrentAdminRole(t *testing.T) {
	for _, tc := range []struct {
		id, body string
		admin    bool
		status   int
	}{
		{"other-admin", `{"decision":"approved"}`, true, 403},
		{testOfficerID, `{"decision":"approved"}`, false, 403},
		{testOfficerID, `{"decision":"rejected"}`, true, 400},
		{testOfficerID, `{"decision":"rejected","reason":"Synthetic reason"}`, true, 200},
	} {
		repo := &fakeEvidenceRepository{admin: tc.admin}
		router := evidenceTestRouter(t, repo, &fakeEvidenceStore{})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/responder-documents/"+testDocumentID+"/review", strings.NewReader(tc.body))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, withEvidenceActor(req, tc.id))
		if w.Code != tc.status {
			t.Fatalf("want HTTP %d, got %d", tc.status, w.Code)
		}
		if tc.status == 200 {
			if repo.decision != "rejected" || repo.reason != "Synthetic reason" {
				t.Fatal("unexpected recorded decision")
			}
		} else if repo.decision != "" {
			t.Fatal("unauthorized or invalid review reached repository")
		}
	}
}

func TestOfficerDownloadIsPrivateAttachment(t *testing.T) {
	router := evidenceTestRouter(t, &fakeEvidenceRepository{admin: true}, &fakeEvidenceStore{body: []byte("%PDF-1.4\n")})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/admin/responder-documents/"+testDocumentID+"/file", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, withEvidenceActor(request, testOfficerID))
	if response.Code != http.StatusOK || response.Body.String() != "%PDF-1.4\n" ||
		response.Header().Get("Cache-Control") != "no-store" ||
		response.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(response.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatal("officer download was not served as a private attachment")
	}
}
