package responder

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrProfileNotFound      = errors.New("responder profile not found")
	ErrInvalidAvailability  = errors.New("invalid availability")
	ErrVerificationRequired = errors.New("current verification evidence required")
	ErrActiveJourney        = errors.New("responder has an active journey")
)

type Availability struct {
	VerificationStatus string    `json:"verificationStatus"`
	AvailabilityStatus string    `json:"availabilityStatus"`
	HasActiveJourney   bool      `json:"hasActiveJourney"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

type DocumentRequirementStatus struct {
	ResponderType  string `json:"responderType"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	Mandatory      bool   `json:"mandatory"`
	ExpiryRequired bool   `json:"expiryRequired"`
	Status         string `json:"status"`
}

const activeJourneySQL = `EXISTS (
	SELECT 1 FROM emergency_responder_assignments a
	WHERE a.responder_id = p.user_id AND a.ended_at IS NULL
)`

const responderProfileSQL = `p.user_id = $1 AND EXISTS (
	SELECT 1 FROM user_roles r WHERE r.user_id = p.user_id AND r.role = 'responder'
)`

func (repo *Repository) Status(ctx context.Context, userID string) (ApplicationResult, error) {
	var result ApplicationResult
	err := repo.pool.QueryRow(ctx, `
		SELECT p.user_id, ARRAY(
			SELECT rt.code FROM responder_profile_types pt
			JOIN responder_types rt ON rt.id = pt.responder_type_id
			WHERE pt.responder_user_id = p.user_id ORDER BY rt.code
		), p.verification_status, p.availability_status, p.created_at,
		COALESCE((
			SELECT jsonb_agg(jsonb_build_object(
				'responderType', rt.code, 'code', req.requirement_code,
				'name', req.name, 'mandatory', req.is_mandatory, 'expiryRequired', req.expiry_required,
				'status', CASE
					WHEN d.expires_at <= CURRENT_TIMESTAMP THEN 'expired'
					ELSE COALESCE(d.status, 'missing')
				END
			) ORDER BY rt.code, req.requirement_code)
			FROM responder_profile_types pt
			JOIN responder_types rt ON rt.id = pt.responder_type_id AND rt.is_active
			JOIN responder_document_requirements req ON req.responder_type_id = rt.id AND req.is_active
			LEFT JOIN LATERAL (
				SELECT status, expires_at FROM responder_documents
				WHERE responder_user_id = p.user_id AND responder_type_id = rt.id AND requirement_id = req.id
				ORDER BY uploaded_at DESC, id DESC LIMIT 1
			) d ON TRUE
			WHERE pt.responder_user_id = p.user_id
		), '[]'::jsonb)
		FROM responder_profiles p WHERE `+responderProfileSQL, userID).Scan(
		&result.UserID, &result.TypeCodes, &result.Verification, &result.Availability, &result.CreatedAt, &result.Requirements,
	)
	return result, profileError(err)
}

func (repo *Repository) GetAvailability(ctx context.Context, userID string) (Availability, error) {
	var result Availability
	err := repo.pool.QueryRow(ctx, `
		SELECT UPPER(p.verification_status), UPPER(p.availability_status), `+activeJourneySQL+`, p.updated_at
		FROM responder_profiles p WHERE `+responderProfileSQL, userID).Scan(
		&result.VerificationStatus, &result.AvailabilityStatus, &result.HasActiveJourney, &result.UpdatedAt,
	)
	return result, profileError(err)
}

func (repo *Repository) SetAvailability(ctx context.Context, userID, status string) (Availability, error) {
	if status != "ONLINE" && status != "OFFLINE" {
		return Availability{}, ErrInvalidAvailability
	}

	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return Availability{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var verification string
	if err := tx.QueryRow(ctx, `
		SELECT p.verification_status FROM responder_profiles p
		WHERE `+responderProfileSQL+` FOR UPDATE OF p`, userID).Scan(&verification); err != nil {
		return Availability{}, profileError(err)
	}

	var active bool
	if err := tx.QueryRow(ctx, `SELECT `+activeJourneySQL+` FROM responder_profiles p WHERE p.user_id = $1`,
		userID).Scan(&active); err != nil {
		return Availability{}, err
	}
	if status == "ONLINE" {
		if verification != "verified" {
			return Availability{}, ErrVerificationRequired
		}
		if active {
			return Availability{}, ErrActiveJourney
		}

		var eligible bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM responder_profile_types pt JOIN responder_types rt ON rt.id = pt.responder_type_id
				WHERE pt.responder_user_id = $1 AND rt.is_active
			) AND NOT EXISTS (
				SELECT 1 FROM responder_profile_types pt JOIN responder_types rt ON rt.id = pt.responder_type_id
				WHERE pt.responder_user_id = $1 AND NOT rt.is_active
			) AND NOT EXISTS (
				SELECT 1 FROM responder_profile_types pt
				JOIN responder_document_requirements req ON req.responder_type_id = pt.responder_type_id
				WHERE pt.responder_user_id = $1 AND req.is_active AND req.is_mandatory
				AND NOT EXISTS (
					SELECT 1 FROM responder_documents d
					WHERE d.responder_user_id = pt.responder_user_id
					AND d.responder_type_id = pt.responder_type_id AND d.requirement_id = req.id
					AND d.status = 'approved'
					AND (d.issued_at IS NULL OR d.issued_at <= clock_timestamp())
					AND (d.expires_at > clock_timestamp() OR (d.expires_at IS NULL AND NOT req.expiry_required))
				)
			)`, userID).Scan(&eligible); err != nil {
			return Availability{}, err
		}
		if !eligible {
			return Availability{}, ErrVerificationRequired
		}
	}

	result := Availability{
		VerificationStatus: strings.ToUpper(verification),
		AvailabilityStatus: status,
		HasActiveJourney:   active,
	}
	if err := tx.QueryRow(ctx, `
		UPDATE responder_profiles SET availability_status = $2, updated_at = clock_timestamp()
		WHERE user_id = $1 RETURNING updated_at
	`, userID, strings.ToLower(status)).Scan(&result.UpdatedAt); err != nil {
		return Availability{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Availability{}, err
	}
	return result, nil
}

func profileError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrProfileNotFound
	}
	if err != nil {
		return fmt.Errorf("load responder profile: %w", err)
	}
	return nil
}
