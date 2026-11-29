CREATE TABLE email_change_tokens (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    old_email text NOT NULL DEFAULT '',
    new_email text NOT NULL CHECK (length(trim(new_email)) BETWEEN 3 AND 320),
    old_notification_payload_enc bytea,
    old_notification_idempotency_key text
        CHECK (old_notification_idempotency_key IS NULL OR length(old_notification_idempotency_key) BETWEEN 1 AND 200),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    CHECK (created_at < expires_at),
    CHECK (
        (old_email = '' AND old_notification_payload_enc IS NULL AND old_notification_idempotency_key IS NULL)
        OR
        (old_email <> '' AND old_notification_payload_enc IS NOT NULL AND old_notification_idempotency_key IS NOT NULL)
    )
);

CREATE UNIQUE INDEX email_change_pending_user_idx
    ON email_change_tokens (user_id)
    WHERE consumed_at IS NULL;

CREATE UNIQUE INDEX email_change_pending_address_idx
    ON email_change_tokens (lower(new_email))
    WHERE consumed_at IS NULL;

CREATE INDEX email_change_expiry_idx
    ON email_change_tokens (expires_at)
    WHERE consumed_at IS NULL;
