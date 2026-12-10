package responder

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Terna27/Aidora/apps/backend/internal/api"
	"github.com/Terna27/Aidora/apps/backend/internal/auth"
	"github.com/jackc/pgx/v5"
)

type OfferPickup struct {
	Address   *string  `json:"address,omitempty"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

type ActiveDispatchOffer struct {
	OfferID     string      `json:"offerId"`
	EmergencyID string      `json:"emergencyId"`
	Status      string      `json:"status"`
	CreatedAt   time.Time   `json:"createdAt"`
	ExpiresAt   time.Time   `json:"expiresAt"`
	Pickup      OfferPickup `json:"pickup"`
}

// ActiveOffers reads current eligibility and the owned offer in one database snapshot.
func (repo *Repository) ActiveOffers(ctx context.Context, userID string) ([]ActiveDispatchOffer, error) {
	var offer ActiveDispatchOffer
	var offerID, emergencyID, status *string
	var createdAt, expiresAt *time.Time
	err := repo.pool.QueryRow(ctx, `
		SELECT o.id::text, o.emergency_id::text, o.status, o.created_at, o.expires_at,
		       o.address, o.latitude, o.longitude
		FROM responder_profiles p
		LEFT JOIN LATERAL (
			SELECT d.id, d.emergency_id, d.status, d.created_at, d.expires_at,
			       NULLIF(concat_ws(', ', NULLIF(e.street_address, ''),
			                             NULLIF(e.landmark, ''),
			                             NULLIF(e.village_community, '')), '') AS address,
			       e.latitude, e.longitude
			FROM dispatch_offers d
			JOIN emergencies e ON e.id = d.emergency_id
			WHERE d.responder_id = p.user_id AND d.status = 'PENDING'
			  AND d.expires_at > clock_timestamp()
			  AND e.current_state = 'DISPATCHING'
			  AND NOT EXISTS (
			      SELECT 1 FROM emergency_responder_assignments a
			      WHERE a.emergency_id = e.id AND a.ended_at IS NULL
			  )
		) o ON TRUE
		WHERE `+responderProfileSQL+`
		  AND p.verification_status = 'verified' AND p.availability_status = 'online'
		  AND NOT (`+activeJourneySQL+`) AND (`+currentEvidenceSQL+`)`, userID).
		Scan(&offerID, &emergencyID, &status, &createdAt, &expiresAt,
			&offer.Pickup.Address, &offer.Pickup.Latitude, &offer.Pickup.Longitude)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrResponderNotDispatchable
	}
	if err != nil {
		return nil, fmt.Errorf("read active dispatch offer: %w", err)
	}
	if offerID == nil {
		return []ActiveDispatchOffer{}, nil
	}
	offer.OfferID, offer.EmergencyID, offer.Status = *offerID, *emergencyID, *status
	offer.CreatedAt, offer.ExpiresAt = *createdAt, *expiresAt
	return []ActiveDispatchOffer{offer}, nil
}

func (service *Service) ActiveOffers(ctx context.Context, userID string) ([]ActiveDispatchOffer, error) {
	return service.repository.ActiveOffers(ctx, userID)
}

func (handler *Handler) ActiveOffers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		_ = api.WriteError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication is required.", nil)
		return
	}
	offers, err := handler.service.ActiveOffers(r.Context(), principal.UserID)
	if errors.Is(err, ErrResponderNotDispatchable) {
		_ = api.WriteError(w, http.StatusForbidden, "RESPONDER_NOT_ELIGIBLE", "Current responder eligibility is required to view offers.", nil)
		return
	}
	if err != nil {
		_ = api.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load dispatch offers.", nil)
		return
	}
	_ = api.WriteSuccess(w, http.StatusOK, struct {
		Offers []ActiveDispatchOffer `json:"offers"`
	}{Offers: offers})
}
