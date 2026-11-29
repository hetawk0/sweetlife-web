ALTER TABLE users
    ADD COLUMN platform_role text NOT NULL DEFAULT 'user'
        CHECK (platform_role IN ('user', 'super_admin')),
    ADD COLUMN email_verified_at timestamptz,
    ADD COLUMN totp_secret_enc bytea,
    ADD COLUMN totp_pending_secret_enc bytea,
    ADD COLUMN totp_enabled_at timestamptz,
    ADD COLUMN last_authenticated_at timestamptz;

CREATE TABLE auth_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    device_name text NOT NULL DEFAULT '' CHECK (length(device_name) <= 120),
    user_agent text NOT NULL DEFAULT '' CHECK (length(user_agent) <= 512),
    access_token_hash bytea NOT NULL UNIQUE CHECK (octet_length(access_token_hash) = 32),
    access_expires_at timestamptz NOT NULL,
    csrf_token_hash bytea NOT NULL CHECK (octet_length(csrf_token_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    mfa_verified_at timestamptz,
    CHECK (created_at < access_expires_at AND access_expires_at < expires_at)
);

CREATE INDEX auth_sessions_user_active_idx
    ON auth_sessions (user_id, last_seen_at DESC)
    WHERE revoked_at IS NULL;

CREATE TABLE refresh_tokens (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    session_id uuid NOT NULL REFERENCES auth_sessions (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    replaced_by_hash bytea REFERENCES refresh_tokens (token_hash) ON DELETE SET NULL,
    CHECK (created_at < expires_at),
    CHECK (replaced_by_hash IS NULL OR (
        octet_length(replaced_by_hash) = 32 AND replaced_by_hash <> token_hash
    ))
);

CREATE INDEX refresh_tokens_session_idx
    ON refresh_tokens (session_id, created_at DESC)
    WHERE consumed_at IS NULL;

CREATE TABLE password_reset_tokens (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    CHECK (created_at < expires_at)
);

CREATE INDEX password_reset_tokens_user_active_idx
    ON password_reset_tokens (user_id, expires_at DESC)
    WHERE consumed_at IS NULL;

CREATE TABLE oauth_identities (
    provider text NOT NULL CHECK (provider IN ('google')),
    subject text NOT NULL CHECK (length(trim(subject)) > 0),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    email text NOT NULL CHECK (length(trim(email)) > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, subject),
    UNIQUE (provider, user_id)
);

CREATE INDEX oauth_identities_user_idx
    ON oauth_identities (user_id);

CREATE TABLE user_invitations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    email text NOT NULL CHECK (length(trim(email)) > 0),
    role company_role NOT NULL CHECK (role <> 'owner'),
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    invited_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    accepted_at timestamptz,
    revoked_at timestamptz,
    CHECK (created_at < expires_at),
    CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);

CREATE UNIQUE INDEX user_invitations_pending_email_idx
    ON user_invitations (company_id, lower(email))
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE INDEX user_invitations_pending_expiry_idx
    ON user_invitations (expires_at)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE TABLE auth_rate_limits (
    bucket_hash bytea PRIMARY KEY CHECK (octet_length(bucket_hash) = 32),
    window_started_at timestamptz NOT NULL,
    attempts integer NOT NULL CHECK (attempts >= 0),
    blocked_until timestamptz
);
