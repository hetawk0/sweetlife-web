BEGIN;

CREATE TYPE company_role AS ENUM (
    'owner',
    'manager',
    'accountant',
    'warehouse',
    'agent',
    'viewer'
);

CREATE TYPE membership_status AS ENUM ('active', 'deactivated');

CREATE TABLE company_groups (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (length(trim(name)) > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name text NOT NULL CHECK (length(trim(full_name)) > 0),
    email text,
    phone text,
    password_hash text NOT NULL,
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT users_require_login_identifier CHECK (
        (email IS NOT NULL AND length(trim(email)) > 0)
        OR (phone IS NOT NULL AND length(trim(phone)) > 0)
    )
);

CREATE UNIQUE INDEX users_email_unique
    ON users (lower(email))
    WHERE email IS NOT NULL;

CREATE UNIQUE INDEX users_phone_unique
    ON users (phone)
    WHERE phone IS NOT NULL;

CREATE TABLE companies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id uuid NOT NULL REFERENCES company_groups (id) ON DELETE RESTRICT,
    name text NOT NULL CHECK (length(trim(name)) > 0),
    legal_name text,
    base_currency char(3) NOT NULL CHECK (base_currency IN ('USD', 'LRD')),
    time_zone text NOT NULL DEFAULT 'Africa/Monrovia',
    financial_year_start_month smallint NOT NULL DEFAULT 1
        CHECK (financial_year_start_month BETWEEN 1 AND 12),
    financial_year_start_day smallint NOT NULL DEFAULT 1
        CHECK (financial_year_start_day BETWEEN 1 AND 31),
    is_active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT companies_group_name_unique UNIQUE (group_id, name)
);

CREATE TABLE memberships (
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    role company_role NOT NULL,
    status membership_status NOT NULL DEFAULT 'active',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, user_id)
);

CREATE INDEX memberships_user_active_idx
    ON memberships (user_id, company_id)
    WHERE status = 'active';

CREATE TABLE audit_log (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid REFERENCES companies (id) ON DELETE RESTRICT,
    actor_user_id uuid REFERENCES users (id) ON DELETE RESTRICT,
    action text NOT NULL CHECK (length(trim(action)) > 0),
    entity_type text NOT NULL CHECK (length(trim(entity_type)) > 0),
    entity_id uuid,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    device_id text,
    request_id text,
    before_values jsonb,
    after_values jsonb,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX audit_log_company_time_idx
    ON audit_log (company_id, occurred_at DESC);

CREATE FUNCTION prevent_audit_log_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'audit_log records are append-only';
END;
$$;

CREATE TRIGGER audit_log_no_update
    BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION prevent_audit_log_mutation();

COMMIT;
