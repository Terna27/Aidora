package responder

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrEvidenceNotFound  = errors.New("evidence not found")
	ErrEvidenceForbidden = errors.New("evidence access forbidden")
	ErrEvidenceConflict  = errors.New("evidence is no longer reviewable or already pending")
)

type Evidence struct {
	ID              string     `json:"id"`
	ResponderID     string     `json:"responderId,omitempty"`
	ResponderType   string     `json:"responderType"`
	RequirementCode string     `json:"requirementCode"`
	Status          string     `json:"status"`
	UploadedAt      time.Time  `json:"uploadedAt"`
	ExpiresAt       *time.Time `json:"expiresAt,omitempty"`
	StorageKey      string     `json:"-"`
	MIME            string     `json:"-"`
	Size            int64      `json:"-"`
}

type evidenceUpload struct {
	ResponderType, RequirementCode, StorageKey, Filename, MIME string
	Size                                                       int64
	ExpiresAt                                                  *time.Time
}

const evidenceRequirementSQL = `
	SELECT rt.id, req.id, req.expiry_required
	FROM responder_profiles p
	JOIN user_roles role ON role.user_id = p.user_id AND role.role = 'responder'
	JOIN responder_profile_types pt ON pt.responder_user_id = p.user_id
	JOIN responder_types rt ON rt.id = pt.responder_type_id AND rt.is_active
	JOIN responder_document_requirements req ON req.responder_type_id = rt.id AND req.is_active
	WHERE p.user_id = $1 AND p.verification_status <> 'suspended'
	AND rt.code = $2 AND req.requirement_code = $3`

func (repo *Repository) EvidenceRequirement(ctx context.Context, userID, responderType, code string) (bool, error) {
	var typeID, requirementID string
	var expires bool
	err := repo.pool.QueryRow(ctx, evidenceRequirementSQL, userID, responderType, code).Scan(&typeID, &requirementID, &expires)
	return expires, evidenceError(err)
}

func (repo *Repository) SaveEvidence(ctx context.Context, userID string, upload evidenceUpload) (Evidence, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Evidence{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var typeID, requirementID string
	var expiryRequired bool
	err = tx.QueryRow(ctx, evidenceRequirementSQL+` FOR UPDATE OF p`, userID, upload.ResponderType, upload.RequirementCode).
		Scan(&typeID, &requirementID, &expiryRequired)
	if err != nil {
		return Evidence{}, evidenceError(err)
	}
	if expiryRequired && upload.ExpiresAt == nil {
		return Evidence{}, ErrEvidenceConflict
	}
	result := Evidence{ResponderType: upload.ResponderType, RequirementCode: upload.RequirementCode,
		Status: "pending", ExpiresAt: upload.ExpiresAt}
	err = tx.QueryRow(ctx, `
		INSERT INTO responder_documents
		(responder_user_id, responder_type_id, requirement_id, storage_key, original_filename, mime_type, file_size_bytes, expires_at)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8
		WHERE NOT EXISTS (
			SELECT 1 FROM responder_documents
			WHERE responder_user_id = $1 AND responder_type_id = $2 AND requirement_id = $3 AND status = 'pending'
		)
		RETURNING id, uploaded_at
	`, userID, typeID, requirementID, upload.StorageKey, upload.Filename, upload.MIME, upload.Size, upload.ExpiresAt).
		Scan(&result.ID, &result.UploadedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Evidence{}, ErrEvidenceConflict
	}
	if err != nil {
		return Evidence{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Evidence{}, err
	}
	return result, nil
}

func (repo *Repository) IsEvidenceOfficer(ctx context.Context, userID string) (bool, error) {
	var allowed bool
	err := repo.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM user_roles WHERE user_id = $1 AND role = 'admin')
	`, userID).Scan(&allowed)
	return allowed, err
}

const evidenceSelect = `
	SELECT d.id, d.responder_user_id, rt.code, req.requirement_code, d.status, d.uploaded_at, d.expires_at,
		d.storage_key, d.mime_type, d.file_size_bytes
	FROM responder_documents d
	JOIN responder_types rt ON rt.id = d.responder_type_id
	JOIN responder_document_requirements req ON req.id = d.requirement_id`

func scanEvidence(row pgx.Row) (Evidence, error) {
	var d Evidence
	err := row.Scan(&d.ID, &d.ResponderID, &d.ResponderType, &d.RequirementCode, &d.Status, &d.UploadedAt,
		&d.ExpiresAt, &d.StorageKey, &d.MIME, &d.Size)
	return d, evidenceError(err)
}

func (repo *Repository) ListEvidence(ctx context.Context, officerID, responderID string) ([]Evidence, error) {
	if officerID == responderID {
		return nil, ErrEvidenceForbidden
	}
	rows, err := repo.pool.Query(ctx, evidenceSelect+`
		WHERE d.responder_user_id = $1
		AND EXISTS (SELECT 1 FROM user_roles WHERE user_id = $2 AND role = 'admin')
		ORDER BY d.uploaded_at DESC, d.id DESC LIMIT 100
	`, responderID, officerID)
	return collectEvidence(rows, err)
}

func (repo *Repository) EvidenceQueue(ctx context.Context, officerID string) ([]Evidence, error) {
	rows, err := repo.pool.Query(ctx, evidenceSelect+`
		WHERE d.responder_user_id <> $1 AND d.status = 'pending'
		AND EXISTS (SELECT 1 FROM user_roles WHERE user_id = $1 AND role = 'admin')
		ORDER BY d.uploaded_at, d.id LIMIT 100
	`, officerID)
	return collectEvidence(rows, err)
}

func collectEvidence(rows pgx.Rows, err error) ([]Evidence, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Evidence{}
	for rows.Next() {
		document, err := scanEvidence(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, document)
	}
	return result, rows.Err()
}

func (repo *Repository) EvidenceFile(ctx context.Context, officerID, id string) (Evidence, error) {
	return scanEvidence(repo.pool.QueryRow(ctx, evidenceSelect+`
		WHERE d.id = $1 AND d.responder_user_id <> $2
		AND EXISTS (SELECT 1 FROM user_roles WHERE user_id = $2 AND role = 'admin')
	`, id, officerID))
}

func (repo *Repository) ReviewEvidence(ctx context.Context, officerID, id, decision, reason string) (Evidence, error) {
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Evidence{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var userID string
	err = tx.QueryRow(ctx, `
		SELECT p.user_id FROM responder_profiles p
		JOIN responder_documents d ON d.responder_user_id = p.user_id
		WHERE d.id = $1 AND p.user_id <> $2 FOR UPDATE OF p
	`, id, officerID).Scan(&userID)
	if err != nil {
		return Evidence{}, evidenceError(err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE responder_documents d SET status = $2
		FROM responder_document_requirements req
		WHERE d.id = $1 AND d.requirement_id = req.id AND d.status = 'pending'
		AND ($2 = 'rejected' OR (
			(d.expires_at IS NULL AND NOT req.expiry_required) OR d.expires_at > CURRENT_TIMESTAMP
		))
		AND EXISTS (SELECT 1 FROM user_roles WHERE user_id = $3 AND role = 'admin')
	`, id, decision, officerID)
	if err != nil {
		return Evidence{}, err
	}
	if tag.RowsAffected() != 1 {
		return Evidence{}, ErrEvidenceConflict
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO responder_document_reviews (document_id, reviewer_user_id, decision, reason)
		VALUES ($1, $2, $3, NULLIF($4, ''))
	`, id, officerID, decision, reason); err != nil {
		return Evidence{}, err
	}

	result, err := scanEvidence(tx.QueryRow(ctx, evidenceSelect+` WHERE d.id = $1`, id))
	if err != nil {
		return Evidence{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Evidence{}, err
	}
	return result, nil
}

func evidenceError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEvidenceNotFound
	}
	return err
}
