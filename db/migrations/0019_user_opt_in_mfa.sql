ALTER TABLE users
    ADD COLUMN totp_pending_expires_at timestamptz;
