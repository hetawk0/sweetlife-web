CREATE TABLE email_verification_challenges (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    email text NOT NULL CHECK (length(trim(email)) BETWEEN 3 AND 320),
    code_hash bytea NOT NULL CHECK (octet_length(code_hash) = 32),
    attempts smallint NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    CHECK (created_at < expires_at)
);

CREATE UNIQUE INDEX email_verification_pending_user_idx
    ON email_verification_challenges (user_id)
    WHERE consumed_at IS NULL;

CREATE INDEX email_verification_expiry_idx
    ON email_verification_challenges (expires_at)
    WHERE consumed_at IS NULL;
