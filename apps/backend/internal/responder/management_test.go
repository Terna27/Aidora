package responder

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Terna27/Aidora/apps/backend/internal/auth"
)

type managementTestService struct {
	ApplicationService
	userID string
	status string
	err    error
}

func (service *managementTestService) Status(_ context.Context, userID string) (ApplicationResult, error) {
	service.userID = userID
	return ApplicationResult{UserID: userID, Verification: "pending", Availability: "offline"}, service.err
}

func (service *managementTestService) ActiveOffers(_ context.Context, userID string) ([]ActiveDispatchOffer, error) {
	service.userID = userID
	return []ActiveDispatchOffer{}, service.err
}

func (service *managementTestService) GetAvailability(_ context.Context, userID string) (Availability, error) {
	service.userID = userID
	return Availability{VerificationStatus: "PENDING", AvailabilityStatus: "OFFLINE"}, service.err
}

func (service *managementTestService) SetAvailability(_ context.Context, userID, status string) (Availability, error) {
	service.userID = userID
	service.status = status
	return Availability{AvailabilityStatus: status, UpdatedAt: time.Now()}, service.err
}

func TestManagementUsesAuthenticatedPrincipal(t *testing.T) {
	service := &managementTestService{}
	handler := NewHandler(service)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/responders/me", nil)
	w := httptest.NewRecorder()
	handler.Status(w, request)
	if w.Code != http.StatusUnauthorized || service.userID != "" {
		t.Fatalf("anonymous status request reached service or returned HTTP %d", w.Code)
	}

	request = request.WithContext(auth.WithPrincipal(request.Context(), auth.Principal{UserID: "synthetic-owner"}))
	w = httptest.NewRecorder()
	handler.Status(w, request)
	if w.Code != http.StatusOK || service.userID != "synthetic-owner" {
		t.Fatalf("authenticated status request failed with HTTP %d", w.Code)
	}
}

func TestAvailabilityMapsEligibilityAndRequiresExactRequest(t *testing.T) {
	for _, test := range []struct {
		name   string
		body   string
		err    error
		status int
		code   string
		called bool
	}{
		{"verified offline update", `{"status":"OFFLINE"}`, nil, 200, `"status":"OFFLINE"`, true},
		{"verification required", `{"status":"ONLINE"}`, ErrVerificationRequired, 403, "VERIFICATION_REQUIRED", true},
		{"active journey", `{"status":"ONLINE"}`, ErrActiveJourney, 409, "ACTIVE_JOURNEY", true},
		{"missing profile", `{"status":"ONLINE"}`, ErrProfileNotFound, 404, "RESPONDER_PROFILE_NOT_FOUND", true},
		{"invalid status", `{"status":"BUSY"}`, nil, 400, "INVALID_AVAILABILITY", false},
		{"foreign identity", `{"status":"OFFLINE","userId":"other-user"}`, nil, 400, "INVALID_AVAILABILITY", false},
		{"multiple JSON values", `{"status":"OFFLINE"}{}`, nil, 400, "INVALID_AVAILABILITY", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &managementTestService{err: test.err}
			handler := NewHandler(service)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/responder/availability", strings.NewReader(test.body))
			request = request.WithContext(auth.WithPrincipal(request.Context(), auth.Principal{UserID: "synthetic-owner"}))
			w := httptest.NewRecorder()
			handler.Availability(w, request)
			if w.Code != test.status || !strings.Contains(w.Body.String(), test.code) ||
				(service.userID == "synthetic-owner" && service.status != "") != test.called {
				t.Fatalf("unexpected HTTP %d or service call", w.Code)
			}
		})
	}
}

func TestActiveOffersUsesPrincipalAndDoesNotCache(t *testing.T) {
	for _, test := range []struct {
		name          string
		authenticated bool
		serviceErr    error
		status        int
		body          string
	}{
		{"anonymous", false, nil, http.StatusUnauthorized, "UNAUTHENTICATED"},
		{"eligible with no offers", true, nil, http.StatusOK, `"offers":[]`},
		{"ineligible", true, ErrResponderNotDispatchable, http.StatusForbidden, "RESPONDER_NOT_ELIGIBLE"},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &managementTestService{err: test.serviceErr}
			request := httptest.NewRequest(http.MethodGet, "/api/v1/responder/offers/active?responderId=foreign", nil)
			var owner string
			if test.authenticated {
				owner = "synthetic-owner"
				request = request.WithContext(auth.WithPrincipal(request.Context(), auth.Principal{UserID: owner}))
			}
			w := httptest.NewRecorder()
			NewHandler(service).ActiveOffers(w, request)
			if w.Code != test.status || !strings.Contains(w.Body.String(), test.body) ||
				w.Header().Get("Cache-Control") != "no-store" || service.userID != owner {
				t.Fatalf("HTTP %d, cache %q, called for %q, body %s", w.Code, w.Header().Get("Cache-Control"), service.userID, w.Body)
			}
		})
	}
}
