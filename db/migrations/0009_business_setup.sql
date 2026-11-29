CREATE TABLE system_business_setup (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    group_id uuid NOT NULL UNIQUE REFERENCES company_groups (id) ON DELETE RESTRICT,
    water_company_id uuid NOT NULL UNIQUE REFERENCES companies (id) ON DELETE RESTRICT,
    configured_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    configured_at timestamptz NOT NULL DEFAULT now()
);
