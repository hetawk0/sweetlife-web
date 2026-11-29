ALTER TABLE auth_challenges
    ADD COLUMN mfa_email_code_hash bytea
        CHECK (mfa_email_code_hash IS NULL OR octet_length(mfa_email_code_hash) = 32),
    ADD COLUMN mfa_email_code_requested_at timestamptz,
    ADD COLUMN mfa_email_code_attempts smallint NOT NULL DEFAULT 0
        CHECK (mfa_email_code_attempts BETWEEN 0 AND 5),
    ADD CONSTRAINT auth_challenges_mfa_email_code_consistency CHECK (
        (mfa_email_code_hash IS NULL AND mfa_email_code_requested_at IS NULL AND mfa_email_code_attempts = 0)
        OR (
            mfa_email_code_hash IS NOT NULL
            AND mfa_email_code_requested_at IS NOT NULL
            AND purpose = 'mfa_login'
        )
    );
