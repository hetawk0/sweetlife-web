ALTER TABLE users
    ALTER COLUMN password_hash DROP NOT NULL;

CREATE TABLE auth_challenges (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    purpose text NOT NULL CHECK (purpose IN ('mfa_login', 'mfa_enrollment')),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    attempts smallint NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 10),
    CHECK (created_at < expires_at)
);

CREATE INDEX auth_challenges_user_active_idx
    ON auth_challenges (user_id, expires_at DESC)
    WHERE consumed_at IS NULL;

CREATE TABLE mfa_recovery_codes (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    code_hash bytea NOT NULL CHECK (octet_length(code_hash) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    used_at timestamptz,
    PRIMARY KEY (user_id, code_hash)
);

CREATE INDEX mfa_recovery_codes_active_idx
    ON mfa_recovery_codes (user_id)
    WHERE used_at IS NULL;

CREATE TABLE notification_preferences (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    company_id uuid REFERENCES companies (id) ON DELETE RESTRICT,
    category text NOT NULL CHECK (length(trim(category)) > 0),
    email_enabled boolean NOT NULL DEFAULT true,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX notification_preferences_account_idx
    ON notification_preferences (user_id, category)
    WHERE company_id IS NULL;

CREATE UNIQUE INDEX notification_preferences_company_idx
    ON notification_preferences (user_id, company_id, category)
    WHERE company_id IS NOT NULL;

CREATE TABLE email_outbox (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    category text NOT NULL CHECK (length(trim(category)) > 0),
    template_key text NOT NULL CHECK (length(trim(template_key)) > 0),
    recipient_email text NOT NULL CHECK (length(trim(recipient_email)) > 0),
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    payload_enc bytea,
    idempotency_key text NOT NULL UNIQUE CHECK (length(idempotency_key) BETWEEN 1 AND 200),
    status text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'processing', 'sent', 'failed')),
    attempts smallint NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 20),
    available_at timestamptz NOT NULL DEFAULT now(),
    locked_at timestamptz,
    sent_at timestamptz,
    last_error text CHECK (last_error IS NULL OR length(last_error) <= 512),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX email_outbox_ready_idx
    ON email_outbox (available_at, created_at)
    WHERE status IN ('pending', 'failed');
