package responder

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrInvalidDispatchOffer     = errors.New("dispatch offer requires valid offer, emergency and responder IDs")
	ErrEmergencyNotDispatchable = errors.New("emergency is not available for dispatch")
	ErrResponderNotDispatchable = errors.New("responder is not eligible for dispatch")
	ErrPendingDispatchOffer     = errors.New("emergency or responder already has a pending offer")
	ErrDispatchOfferIDConflict  = errors.New("dispatch offer ID was used for a different emergency or responder")
)

type DispatchOffer struct {
	ID          uuid.UUID
	EmergencyID uuid.UUID
	ResponderID uuid.UUID
	Status      string
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// CreateDispatchOffer persists an offer for a caller-selected responder. The caller
// must retain offerID across retries and enforce the approved operational selection rules.
func (repo *Repository) CreateDispatchOffer(ctx context.Context, offerID, emergencyID, responderID uuid.UUID) (DispatchOffer, error) {
	if offerID == uuid.Nil || emergencyID == uuid.Nil || responderID == uuid.Nil {
		return DispatchOffer{}, ErrInvalidDispatchOffer
	}
	tx, err := repo.pool.Begin(ctx)
	if err != nil {
		return DispatchOffer{}, fmt.Errorf("begin dispatch offer transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Match patient cancellation's emergency lock, then take the profile lock used
	// by availability and evidence writers. Future assignment writers use this order.
	var state string
	err = tx.QueryRow(ctx, `SELECT current_state FROM emergencies WHERE id = $1 FOR UPDATE`, emergencyID).Scan(&state)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DispatchOffer{}, fmt.Errorf("lock emergency for dispatch: %w", err)
	}

	existing, err := readDispatchOffer(ctx, tx, offerID, emergencyID, responderID)
	if !errors.Is(err, pgx.ErrNoRows) {
		return existing, err
	}
	if state != "DISPATCHING" {
		return DispatchOffer{}, ErrEmergencyNotDispatchable
	}

	var verification, availability string
	err = tx.QueryRow(ctx, `
		SELECT p.verification_status, p.availability_status
		FROM responder_profiles p WHERE `+responderProfileSQL+` FOR UPDATE OF p`,
		responderID).Scan(&verification, &availability)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DispatchOffer{}, fmt.Errorf("lock responder for dispatch: %w", err)
	}
	if verification != "verified" || availability != "online" {
		return DispatchOffer{}, ErrResponderNotDispatchable
	}

	var evidence, responderAssigned, emergencyAssigned bool
	err = tx.QueryRow(ctx, `
		SELECT (`+currentEvidenceSQL+`), `+activeJourneySQL+`,
		       EXISTS (SELECT 1 FROM emergency_responder_assignments
		               WHERE emergency_id = $2 AND ended_at IS NULL)
		FROM responder_profiles p WHERE p.user_id = $1`, responderID, emergencyID).
		Scan(&evidence, &responderAssigned, &emergencyAssigned)
	if err != nil {
		return DispatchOffer{}, fmt.Errorf("check dispatch eligibility: %w", err)
	}
	if emergencyAssigned {
		return DispatchOffer{}, ErrEmergencyNotDispatchable
	}
	if !evidence || responderAssigned {
		return DispatchOffer{}, ErrResponderNotDispatchable
	}

	// Lock stale offers in ID order, including a stale offer for this responder
	// on a different emergency. Partial unique indexes enforce both pending limits.
	_, err = tx.Exec(ctx, `
		WITH stale AS (
			SELECT id FROM dispatch_offers
			WHERE status = 'PENDING' AND expires_at <= clock_timestamp()
			  AND (emergency_id = $1 OR responder_id = $2)
			ORDER BY id FOR UPDATE
		)
		UPDATE dispatch_offers o SET status = 'EXPIRED'
		FROM stale WHERE o.id = stale.id`, emergencyID, responderID)
	if err != nil {
		return DispatchOffer{}, fmt.Errorf("expire stale dispatch offers: %w", err)
	}

	var offer DispatchOffer
	err = tx.QueryRow(ctx, `
		WITH stamp AS (SELECT clock_timestamp() AS created_at)
		INSERT INTO dispatch_offers (id, emergency_id, responder_id, created_at, expires_at)
		SELECT $1, $2, $3, created_at, created_at + INTERVAL '30 seconds' FROM stamp
		ON CONFLICT DO NOTHING
		RETURNING id, emergency_id, responder_id, status, created_at, expires_at`,
		offerID, emergencyID, responderID).
		Scan(&offer.ID, &offer.EmergencyID, &offer.ResponderID, &offer.Status, &offer.CreatedAt, &offer.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, err := readDispatchOffer(ctx, tx, offerID, emergencyID, responderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return DispatchOffer{}, ErrPendingDispatchOffer
		}
		return existing, err
	}
	if err != nil {
		return DispatchOffer{}, fmt.Errorf("insert dispatch offer: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DispatchOffer{}, fmt.Errorf("commit dispatch offer: %w", err)
	}
	return offer, nil
}

func readDispatchOffer(ctx context.Context, tx pgx.Tx, offerID, emergencyID, responderID uuid.UUID) (DispatchOffer, error) {
	var offer DispatchOffer
	err := tx.QueryRow(ctx, `
		SELECT id, emergency_id, responder_id,
		       CASE WHEN status = 'PENDING' AND expires_at <= clock_timestamp() THEN 'EXPIRED' ELSE status END,
		       created_at, expires_at
		FROM dispatch_offers WHERE id = $1`, offerID).
		Scan(&offer.ID, &offer.EmergencyID, &offer.ResponderID, &offer.Status, &offer.CreatedAt, &offer.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return DispatchOffer{}, err
	}
	if err != nil {
		return DispatchOffer{}, fmt.Errorf("read dispatch offer: %w", err)
	}
	if offer.EmergencyID != emergencyID || offer.ResponderID != responderID {
		return DispatchOffer{}, ErrDispatchOfferIDConflict
	}
	return offer, nil
}
