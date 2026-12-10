package responder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/Terna27/Aidora/apps/backend/internal/api"
	"github.com/Terna27/Aidora/apps/backend/internal/auth"
	"io"
	"log"
	"net/http"
)

const maxApplicationBodySize = 1 << 20

func decodeApplicationRequest(
	w http.ResponseWriter,
	r *http.Request,
) (ApplicationRequest, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxApplicationBodySize)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var request ApplicationRequest
	if err := decoder.Decode(&request); err != nil {
		return ApplicationRequest{}, err
	}

	// Reject additional JSON values after the request object.
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return ApplicationRequest{}, errors.New("request must contain exactly one JSON object")
	}

	// Reject null, arrays and other non-object JSON values.
	body, err := json.Marshal(request)
	if err != nil {
		return ApplicationRequest{}, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return ApplicationRequest{}, errors.New("empty request")
	}

	return request, nil
}

type ApplicationService interface {
	Status(ctx context.Context, userID string) (ApplicationResult, error)
	ActiveOffers(ctx context.Context, userID string) ([]ActiveDispatchOffer, error)
	GetAvailability(ctx context.Context, userID string) (Availability, error)
	SetAvailability(ctx context.Context, userID, status string) (Availability, error)
	Apply(
		ctx context.Context,
		userID string,
		request ApplicationRequest,
	) (ApplicationResult, error)
}

type Handler struct {
	service  ApplicationService
	evidence *EvidenceHandler
}

func NewHandler(service ApplicationService) *Handler {
	return &Handler{service: service}
}

func (handler *Handler) Apply(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		_ = api.WriteError(
			w,
			http.StatusUnauthorized,
			"UNAUTHENTICATED",
			"Authentication is required.",
			nil,
		)
		return
	}

	request, err := decodeApplicationRequest(w, r)
	if err != nil {
		_ = api.WriteError(
			w,
			http.StatusBadRequest,
			"INVALID_RESPONDER_APPLICATION",
			"Request body contains invalid or unsupported fields.",
			nil,
		)
		return
	}

	result, err := handler.service.Apply(r.Context(), principal.UserID, request)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidApplication),
			errors.Is(err, ErrInvalidServiceDescription):
			_ = api.WriteError(
				w,
				http.StatusBadRequest,
				"INVALID_RESPONDER_APPLICATION",
				"The responder application details are invalid.",
				nil,
			)

		case errors.Is(err, ErrUserNotFound):
			_ = api.WriteError(
				w,
				http.StatusUnauthorized,
				"ACCOUNT_NOT_FOUND",
				"The account could not be found.",
				nil,
			)

		case errors.Is(err, ErrPatientRoleRequired):
			_ = api.WriteError(
				w,
				http.StatusForbidden,
				"PATIENT_ROLE_REQUIRED",
				"A patient account is required to apply as a responder.",
				nil,
			)

		case errors.Is(err, ErrAlreadyApplied):
			_ = api.WriteError(
				w,
				http.StatusConflict,
				"RESPONDER_APPLICATION_EXISTS",
				"A responder application already exists for this account.",
				nil,
			)

		case errors.Is(err, ErrInvalidResponderType):
			_ = api.WriteError(
				w,
				http.StatusBadRequest,
				"INVALID_RESPONDER_TYPE",
				"One or more selected responder types are unavailable.",
				nil,
			)

		default:
			log.Printf("failed to create responder application: %v", err)
			_ = api.WriteError(
				w,
				http.StatusInternalServerError,
				"INTERNAL_ERROR",
				"An unexpected error occurred.",
				nil,
			)
		}
		return
	}

	if err := api.WriteSuccess(w, http.StatusCreated, result); err != nil {
		log.Printf("failed to write responder application response: %v", err)
	}
}

func (handler *Handler) Status(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeManagementResult(w, nil, errManagementUnauthenticated)
		return
	}
	status, err := handler.service.Status(r.Context(), principal.UserID)
	writeManagementResult(w, status, err)
}

func (handler *Handler) Availability(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeManagementResult(w, nil, errManagementUnauthenticated)
		return
	}

	if r.Method == http.MethodGet {
		status, err := handler.service.GetAvailability(r.Context(), principal.UserID)
		writeManagementResult(w, status, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()
	var request struct {
		Status string `json:"status"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeManagementResult(w, nil, ErrInvalidAvailability)
		return
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF ||
		(request.Status != "ONLINE" && request.Status != "OFFLINE") {
		writeManagementResult(w, nil, ErrInvalidAvailability)
		return
	}
	status, err := handler.service.SetAvailability(r.Context(), principal.UserID, request.Status)
	writeManagementResult(w, map[string]any{"status": status.AvailabilityStatus, "updatedAt": status.UpdatedAt}, err)
}

var errManagementUnauthenticated = errors.New("responder management requires authentication")

func writeManagementResult(w http.ResponseWriter, result any, err error) {
	switch {
	case err == nil:
		_ = api.WriteSuccess(w, http.StatusOK, result)
	case errors.Is(err, errManagementUnauthenticated):
		_ = api.WriteError(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Authentication is required.", nil)
	case errors.Is(err, ErrProfileNotFound):
		_ = api.WriteError(w, http.StatusNotFound, "RESPONDER_PROFILE_NOT_FOUND", "No responder profile is available for this account.", nil)
	case errors.Is(err, ErrInvalidAvailability):
		_ = api.WriteError(w, http.StatusBadRequest, "INVALID_AVAILABILITY", "Availability must be ONLINE or OFFLINE.", nil)
	case errors.Is(err, ErrVerificationRequired):
		_ = api.WriteError(w, http.StatusForbidden, "VERIFICATION_REQUIRED", "Current verification and mandatory evidence are required to go online.", nil)
	case errors.Is(err, ErrActiveJourney):
		_ = api.WriteError(w, http.StatusConflict, "ACTIVE_JOURNEY", "A responder with an active journey cannot become available for another assignment.", nil)
	default:
		log.Printf("responder management failed: %v", err)
		_ = api.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}
