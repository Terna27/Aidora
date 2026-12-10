package responder

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Terna27/Aidora/apps/backend/internal/emergency"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDispatchOfferRepository(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires a disposable PostgreSQL database with dispatch migrations")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid disposable database configuration")
	}
	if config.ConnConfig.Host != "127.0.0.1" || !strings.HasPrefix(config.ConnConfig.Database, "aidora_") ||
		!strings.Contains(config.ConnConfig.Database, "_test_") || len(config.ConnConfig.Fallbacks) != 0 {
		t.Fatal("dispatch integration test requires a loopback-only disposable aidora test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	fixture := func(t *testing.T) (patients, cases, responders [2]uuid.UUID) {
		t.Helper()
		for i := range patients {
			patients[i], cases[i], responders[i] = uuid.New(), uuid.New(), uuid.New()
		}
		t.Cleanup(func() {
			cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			for _, query := range []string{
				"DELETE FROM dispatch_offers WHERE emergency_id IN ($1, $2)",
				"DELETE FROM emergency_responder_assignments WHERE emergency_id IN ($1, $2)",
				"DELETE FROM emergency_state_history WHERE emergency_id IN ($1, $2)",
				"DELETE FROM emergencies WHERE id IN ($1, $2)",
			} {
				if _, err := pool.Exec(cleanup, query, cases[0], cases[1]); err != nil {
					t.Error(err)
				}
			}
			if _, err := pool.Exec(cleanup, "DELETE FROM responder_documents WHERE responder_user_id IN ($1, $2)", responders[0], responders[1]); err != nil {
				t.Error(err)
			}
			if _, err := pool.Exec(cleanup, "DELETE FROM users WHERE id IN ($1, $2, $3, $4)", patients[0], patients[1], responders[0], responders[1]); err != nil {
				t.Error(err)
			}
		})
		for i := range patients {
			for _, user := range []struct {
				id   uuid.UUID
				role string
			}{{patients[i], "patient"}, {responders[i], "responder"}} {
				execDispatchFixture(t, ctx, pool, `INSERT INTO users (id, full_name, email, password_hash)
					VALUES ($1, 'Synthetic Dispatch Fixture', $2, 'unused-test-placeholder')`,
					user.id, user.id.String()+"@example.invalid")
				execDispatchFixture(t, ctx, pool, `INSERT INTO user_roles (user_id, role) VALUES ($1, $2)`, user.id, user.role)
			}
			execDispatchFixture(t, ctx, pool, `INSERT INTO emergencies (id, patient_id, current_state, location_source, street_address)
				VALUES ($1, $2, 'DISPATCHING', 'MANUAL', 'Synthetic Street')`, cases[i], patients[i])
			execDispatchFixture(t, ctx, pool, `INSERT INTO responder_profiles (user_id, verification_status, availability_status)
				VALUES ($1, 'verified', 'online')`, responders[i])
			execDispatchFixture(t, ctx, pool, `INSERT INTO responder_profile_types (responder_user_id, responder_type_id)
				SELECT $1, id FROM responder_types WHERE code = 'ambulance_driver'`, responders[i])
			execDispatchFixture(t, ctx, pool, `INSERT INTO responder_documents
				(responder_user_id, responder_type_id, requirement_id, storage_key, original_filename, mime_type, file_size_bytes, expires_at, status)
				SELECT pt.responder_user_id, pt.responder_type_id, r.id, 'synthetic/' || r.id::text,
				       'fixture.pdf', 'application/pdf', 12, clock_timestamp() + INTERVAL '1 day', 'approved'
				FROM responder_profile_types pt JOIN responder_document_requirements r ON r.responder_type_id = pt.responder_type_id
				WHERE pt.responder_user_id = $1 AND r.is_active AND r.is_mandatory`, responders[i])
		}
		return
	}

	repo := NewRepository(pool)
	t.Run("retry limits and expiry replacement", func(t *testing.T) {
		_, cases, responders := fixture(t)
		key := uuid.New()
		first, err := repo.CreateDispatchOffer(ctx, key, cases[0], responders[0])
		if err != nil || first.Status != "PENDING" || first.ExpiresAt.Sub(first.CreatedAt) != 30*time.Second {
			t.Fatalf("offer = %+v, error = %v", first, err)
		}
		replay, err := repo.CreateDispatchOffer(ctx, key, cases[0], responders[0])
		if err != nil || replay != first {
			t.Fatalf("retry = %+v, error = %v", replay, err)
		}
		for _, check := range []struct {
			key, caseID, responderID uuid.UUID
			want                     error
		}{
			{key, cases[1], responders[0], ErrDispatchOfferIDConflict},
			{uuid.New(), cases[0], responders[1], ErrPendingDispatchOffer},
			{uuid.New(), cases[1], responders[0], ErrPendingDispatchOffer},
		} {
			if _, err := repo.CreateDispatchOffer(ctx, check.key, check.caseID, check.responderID); !errors.Is(err, check.want) {
				t.Fatalf("got %v, want %v", err, check.want)
			}
		}
		execDispatchFixture(t, ctx, pool, `UPDATE dispatch_offers
			SET created_at = created_at - INTERVAL '31 seconds', expires_at = expires_at - INTERVAL '31 seconds'
			WHERE id = $1`, key)
		replay, err = repo.CreateDispatchOffer(ctx, key, cases[0], responders[0])
		if err != nil || replay.Status != "EXPIRED" {
			t.Fatalf("expired replay = %+v, error = %v", replay, err)
		}
		blocker, err := repo.CreateDispatchOffer(ctx, uuid.New(), cases[1], responders[1])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.CreateDispatchOffer(ctx, uuid.New(), cases[1], responders[0]); !errors.Is(err, ErrPendingDispatchOffer) {
			t.Fatalf("expected replacement conflict, got %v", err)
		}
		assertOfferStatus(t, ctx, pool, key, "PENDING")
		execDispatchFixture(t, ctx, pool, `UPDATE dispatch_offers SET status = 'DECLINED' WHERE id = $1`, blocker.ID)
		if _, err := repo.CreateDispatchOffer(ctx, uuid.New(), cases[1], responders[0]); err != nil {
			t.Fatal(err)
		}
		assertOfferStatus(t, ctx, pool, key, "EXPIRED")
	})

	t.Run("active offers are scoped and filtered", func(t *testing.T) {
		patients, cases, responders := fixture(t)
		key := uuid.New()
		created, err := repo.CreateDispatchOffer(ctx, key, cases[0], responders[0])
		if err != nil {
			t.Fatal(err)
		}
		offers, err := repo.ActiveOffers(ctx, responders[0].String())
		if err != nil || len(offers) != 1 {
			t.Fatalf("owner offers = %+v, error = %v", offers, err)
		}
		offer := offers[0]
		if offer.OfferID != key.String() || offer.EmergencyID != cases[0].String() ||
			offer.Status != "PENDING" || !offer.ExpiresAt.Equal(created.ExpiresAt) ||
			offer.Pickup.Address == nil || *offer.Pickup.Address != "Synthetic Street" ||
			offer.Pickup.Latitude != nil || offer.Pickup.Longitude != nil {
			t.Fatalf("unexpected offer = %+v", offer)
		}
		expectEmpty := func(responderID uuid.UUID) {
			t.Helper()
			offers, err := repo.ActiveOffers(ctx, responderID.String())
			if err != nil || offers == nil || len(offers) != 0 {
				t.Fatalf("expected empty offers, got %+v, error = %v", offers, err)
			}
		}
		expectEmpty(responders[1])
		if _, err := repo.ActiveOffers(ctx, patients[0].String()); !errors.Is(err, ErrResponderNotDispatchable) {
			t.Fatalf("patient read returned %v", err)
		}
		execDispatchFixture(t, ctx, pool, "UPDATE responder_profiles SET availability_status='offline' WHERE user_id=$1", responders[0])
		if _, err := repo.ActiveOffers(ctx, responders[0].String()); !errors.Is(err, ErrResponderNotDispatchable) {
			t.Fatalf("offline read returned %v", err)
		}
		execDispatchFixture(t, ctx, pool, "UPDATE responder_profiles SET availability_status='online' WHERE user_id=$1", responders[0])
		execDispatchFixture(t, ctx, pool, `UPDATE dispatch_offers
			SET created_at = created_at - INTERVAL '31 seconds', expires_at = expires_at - INTERVAL '31 seconds'
			WHERE id = $1`, key)
		expectEmpty(responders[0])
		assertOfferStatus(t, ctx, pool, key, "PENDING")

		execDispatchFixture(t, ctx, pool, `UPDATE emergencies
			SET location_source = 'GPS', location = ST_SetSRID(ST_MakePoint(0, 0), 4326)::geography,
			    latitude = 0, longitude = 0, street_address = NULL, patient_notes = 'Synthetic sensitive notes'
			WHERE id = $1`, cases[0])
		if _, err := repo.CreateDispatchOffer(ctx, uuid.New(), cases[0], responders[0]); err != nil {
			t.Fatal(err)
		}
		offers, err = repo.ActiveOffers(ctx, responders[0].String())
		if err != nil || len(offers) != 1 {
			t.Fatalf("GPS offers = %+v, error = %v", offers, err)
		}
		pickup := offers[0].Pickup
		if pickup.Address != nil || pickup.Latitude == nil || *pickup.Latitude != 0 ||
			pickup.Longitude == nil || *pickup.Longitude != 0 {
			t.Fatalf("unexpected GPS pickup = %+v", pickup)
		}
		execDispatchFixture(t, ctx, pool, "UPDATE responder_documents SET expires_at=clock_timestamp() - INTERVAL '1 second' WHERE responder_user_id=$1", responders[0])
		if _, err := repo.ActiveOffers(ctx, responders[0].String()); !errors.Is(err, ErrResponderNotDispatchable) {
			t.Fatalf("expired evidence read returned %v", err)
		}
		execDispatchFixture(t, ctx, pool, "UPDATE responder_documents SET expires_at=clock_timestamp() + INTERVAL '1 day' WHERE responder_user_id=$1", responders[0])
		execDispatchFixture(t, ctx, pool, "INSERT INTO emergency_responder_assignments (emergency_id, responder_id) VALUES ($1, $2)", cases[1], responders[0])
		if _, err := repo.ActiveOffers(ctx, responders[0].String()); !errors.Is(err, ErrResponderNotDispatchable) {
			t.Fatalf("active responder read returned %v", err)
		}
		execDispatchFixture(t, ctx, pool, "UPDATE emergency_responder_assignments SET ended_at=clock_timestamp() WHERE emergency_id=$1", cases[1])
		if _, err := emergency.NewRepository(pool).Cancel(ctx, cases[0].String(), patients[0].String(), nil); err != nil {
			t.Fatal(err)
		}
		expectEmpty(responders[0])
	})

	t.Run("ineligible responders and assigned emergencies", func(t *testing.T) {
		_, cases, responders := fixture(t)
		reject := func(want error) {
			t.Helper()
			if _, err := repo.CreateDispatchOffer(ctx, uuid.New(), cases[0], responders[0]); !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
		}
		execDispatchFixture(t, ctx, pool, "DELETE FROM user_roles WHERE user_id=$1 AND role='responder'", responders[0])
		reject(ErrResponderNotDispatchable)
		execDispatchFixture(t, ctx, pool, "INSERT INTO user_roles (user_id, role) VALUES ($1, 'responder')", responders[0])
		execDispatchFixture(t, ctx, pool, "UPDATE responder_profiles SET verification_status='pending' WHERE user_id=$1", responders[0])
		reject(ErrResponderNotDispatchable)
		execDispatchFixture(t, ctx, pool, "UPDATE responder_profiles SET verification_status='verified' WHERE user_id=$1", responders[0])
		execDispatchFixture(t, ctx, pool, "UPDATE responder_profiles SET availability_status='offline' WHERE user_id=$1", responders[0])
		reject(ErrResponderNotDispatchable)
		execDispatchFixture(t, ctx, pool, "UPDATE responder_profiles SET availability_status='online' WHERE user_id=$1", responders[0])
		execDispatchFixture(t, ctx, pool, "UPDATE responder_documents SET expires_at=clock_timestamp() - INTERVAL '1 second' WHERE responder_user_id=$1", responders[0])
		reject(ErrResponderNotDispatchable)
		execDispatchFixture(t, ctx, pool, "UPDATE responder_documents SET expires_at=clock_timestamp() + INTERVAL '1 day' WHERE responder_user_id=$1", responders[0])
		execDispatchFixture(t, ctx, pool, "INSERT INTO emergency_responder_assignments (emergency_id, responder_id) VALUES ($1, $2)", cases[1], responders[0])
		reject(ErrResponderNotDispatchable)
		execDispatchFixture(t, ctx, pool, "INSERT INTO emergency_responder_assignments (emergency_id, responder_id) VALUES ($1, $2)", cases[0], responders[1])
		reject(ErrEmergencyNotDispatchable)
	})

	t.Run("competing requests", func(t *testing.T) {
		for _, sameEmergency := range []bool{true, false} {
			_, cases, responders := fixture(t)
			secondCase, secondResponder := cases[1], responders[0]
			if sameEmergency {
				secondCase, secondResponder = cases[0], responders[1]
			}
			start := make(chan struct{})
			results := make(chan error, 2)
			for _, pair := range [][2]uuid.UUID{{cases[0], responders[0]}, {secondCase, secondResponder}} {
				go func() {
					<-start
					_, err := repo.CreateDispatchOffer(ctx, uuid.New(), pair[0], pair[1])
					results <- err
				}()
			}
			close(start)
			first, second := <-results, <-results
			if !((first == nil && errors.Is(second, ErrPendingDispatchOffer)) ||
				(second == nil && errors.Is(first, ErrPendingDispatchOffer))) {
				t.Fatalf("same emergency = %v, got %v and %v", sameEmergency, first, second)
			}
		}
	})

	t.Run("offer creation racing patient cancellation", func(t *testing.T) {
		patients, cases, responders := fixture(t)
		key := uuid.New()
		created := make(chan error, 1)
		go func() {
			_, err := repo.CreateDispatchOffer(ctx, key, cases[0], responders[0])
			created <- err
		}()
		_, cancelErr := emergency.NewRepository(pool).Cancel(ctx, cases[0].String(), patients[0].String(), nil)
		offerErr := <-created
		if cancelErr != nil {
			t.Fatal(cancelErr)
		}
		if offerErr == nil {
			assertOfferStatus(t, ctx, pool, key, "CANCELLED")
		} else if !errors.Is(offerErr, ErrEmergencyNotDispatchable) {
			t.Fatal(offerErr)
		}
	})

	t.Run("patient cancellation closes the offer", func(t *testing.T) {
		patients, cases, responders := fixture(t)
		key := uuid.New()
		if _, err := repo.CreateDispatchOffer(ctx, key, cases[0], responders[0]); err != nil {
			t.Fatal(err)
		}
		if _, err := emergency.NewRepository(pool).Cancel(ctx, cases[0].String(), patients[0].String(), nil); err != nil {
			t.Fatal(err)
		}
		assertOfferStatus(t, ctx, pool, key, "CANCELLED")
		if _, err := repo.CreateDispatchOffer(ctx, uuid.New(), cases[0], responders[1]); !errors.Is(err, ErrEmergencyNotDispatchable) {
			t.Fatalf("cancelled emergency accepted: %v", err)
		}
		if _, err := repo.CreateDispatchOffer(ctx, uuid.New(), cases[1], responders[0]); err != nil {
			t.Fatal(err)
		}
	})
}

func execDispatchFixture(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

func assertOfferStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, want string) {
	t.Helper()
	var status string
	if err := pool.QueryRow(ctx, "SELECT status FROM dispatch_offers WHERE id = $1", id).Scan(&status); err != nil || status != want {
		t.Fatalf("stored status = %q, want %q, error = %v", status, want, err)
	}
}
