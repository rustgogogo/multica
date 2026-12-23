-- Per-user Tailscale auth key, encrypted with MULTICA_TAILSCALE_SECRET_KEY
-- (nonce||ciphertext||tag). NULL when the user has not configured a key.
ALTER TABLE "user"
    ADD COLUMN IF NOT EXISTS tailscale_key_encrypted BYTEA;
