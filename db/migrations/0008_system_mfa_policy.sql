CREATE TABLE system_security_settings (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    mfa_required boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO system_security_settings (id, mfa_required)
VALUES (true, false);
