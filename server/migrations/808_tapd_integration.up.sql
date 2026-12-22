-- TAPD integration credentials, one row per workspace. The access token is sealed
-- with MULTICA_TAPD_SECRET_KEY (nonce||ciphertext||tag) and never returned by
-- any endpoint.
CREATE TABLE IF NOT EXISTS tapd_integration (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL,
    access_token_encrypted BYTEA NOT NULL,
    status TEXT NOT NULL DEFAULT 'unverified'
        CHECK (status IN ('unverified', 'connected', 'error')),
    last_verified_at TIMESTAMPTZ,
    last_error TEXT,
    created_by_user_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (workspace_id)
);
