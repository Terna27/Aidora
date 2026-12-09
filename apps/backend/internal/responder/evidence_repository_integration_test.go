package responder

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEvidenceRepositoryLifecycle(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database with the responder migrations")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid disposable database configuration")
	}
	if config.ConnConfig.Host != "127.0.0.1" || !strings.HasPrefix(config.ConnConfig.Database, "aidora_") ||
		!strings.Contains(config.ConnConfig.Database, "_test_") || len(config.ConnConfig.Fallbacks) != 0 {
		t.Fatal("evidence integration test requires a loopback-only disposable aidora test database")
	}
	ctx := context.Background()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("cannot configure disposable database pool")
	}
	defer pool.Close()
	repo := NewRepository(pool)

	owner, officer := uuid.NewString(), uuid.NewString()
	for _, fixture := range []struct{ id, role string }{{owner, "patient"}, {officer, "admin"}} {
		_, err := pool.Exec(ctx, `INSERT INTO users (id, full_name, email, password_hash)
			VALUES ($1, 'Synthetic Evidence Test', $2, 'unused-test-placeholder')`, fixture.id, fixture.id+"@example.invalid")
		if err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `INSERT INTO user_roles (user_id, role) VALUES ($1, $2)`, fixture.id, fixture.role)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		if _, err := pool.Exec(ctx, `DELETE FROM responder_documents WHERE responder_user_id = $1`, owner); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1, $2)`, owner, officer); err != nil {
			t.Error(err)
		}
	}()
	if _, err := repo.Apply(ctx, owner, []string{"paramedic"}, nil); err != nil {
		t.Fatal(err)
	}
	profile, err := repo.Status(ctx, owner)
	if err != nil || len(profile.Requirements) == 0 {
		t.Fatalf("expected seeded evidence requirements: %v", err)
	}
	requirement := profile.Requirements[0]
	for _, item := range profile.Requirements {
		if item.ExpiryRequired {
			requirement = item
			break
		}
	}
	if _, err := repo.EvidenceRequirement(ctx, officer, requirement.ResponderType, requirement.Code); !errors.Is(err, ErrEvidenceNotFound) {
		t.Fatalf("foreign account unexpectedly authorized: %v", err)
	}
	expiry := time.Now().Add(24 * time.Hour).UTC()
	upload := evidenceUpload{
		ResponderType: requirement.ResponderType, RequirementCode: requirement.Code,
		StorageKey: "responder-evidence/" + uuid.NewString(), Filename: "synthetic.pdf",
		MIME: "application/pdf", Size: 25, ExpiresAt: &expiry,
	}
	document, err := repo.SaveEvidence(ctx, owner, upload)
	if err != nil || document.Status != "pending" {
		t.Fatalf("upload was not recorded: %v", err)
	}
	if _, err := repo.SaveEvidence(ctx, owner, upload); !errors.Is(err, ErrEvidenceConflict) {
		t.Fatalf("duplicate pending evidence accepted: %v", err)
	}
	if _, err := repo.EvidenceFile(ctx, owner, document.ID); !errors.Is(err, ErrEvidenceNotFound) {
		t.Fatalf("owner unexpectedly accessed officer file query: %v", err)
	}
	queue, err := repo.EvidenceQueue(ctx, officer)
	if err != nil || len(queue) != 1 || queue[0].ID != document.ID {
		t.Fatalf("officer queue did not contain pending evidence: %v", err)
	}
	storedFile, err := repo.EvidenceFile(ctx, officer, document.ID)
	if err != nil || storedFile.StorageKey != upload.StorageKey {
		t.Fatalf("officer lookup did not locate the object: %v", err)
	}
	if _, err := repo.ReviewEvidence(ctx, owner, document.ID, "approved", ""); !errors.Is(err, ErrEvidenceNotFound) {
		t.Fatalf("own evidence review was not blocked: %v", err)
	}
	if _, err := repo.ReviewEvidence(ctx, officer, document.ID, "approved", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReviewEvidence(ctx, officer, document.ID, "rejected", "synthetic reason"); !errors.Is(err, ErrEvidenceConflict) {
		t.Fatalf("second decision was not blocked: %v", err)
	}
	var audits int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM responder_document_reviews WHERE document_id = $1
		AND reviewer_user_id = $2 AND decision = 'approved'`, document.ID, officer).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("expected one decision in audit history: %v", err)
	}
}
