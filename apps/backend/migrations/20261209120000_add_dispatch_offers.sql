-- +goose Up
CREATE TABLE dispatch_offers (
    id UUID PRIMARY KEY,
    emergency_id UUID NOT NULL REFERENCES emergencies(id) ON DELETE RESTRICT,
    responder_id UUID NOT NULL REFERENCES responder_profiles(user_id) ON DELETE RESTRICT,
    status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'ACCEPTED', 'DECLINED', 'EXPIRED', 'CANCELLED')),
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CHECK (expires_at = created_at + INTERVAL '30 seconds')
);

CREATE UNIQUE INDEX dispatch_offers_pending_emergency_idx
    ON dispatch_offers (emergency_id) WHERE status = 'PENDING';

CREATE UNIQUE INDEX dispatch_offers_pending_responder_idx
    ON dispatch_offers (responder_id) WHERE status = 'PENDING';

-- +goose Down
DROP TABLE dispatch_offers;
