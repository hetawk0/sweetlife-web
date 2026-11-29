CREATE TABLE business_contacts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    contact_type varchar(16) NOT NULL CHECK (contact_type IN ('customer', 'supplier')),
    name text NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 160),
    phone varchar(40) CHECK (phone IS NULL OR length(trim(phone)) BETWEEN 1 AND 40),
    email varchar(254) CHECK (email IS NULL OR length(trim(email)) BETWEEN 3 AND 254),
    address text CHECK (address IS NULL OR length(trim(address)) <= 500),
    credit_limit_minor bigint NOT NULL DEFAULT 0
        CHECK (credit_limit_minor BETWEEN 0 AND 9000000000000000),
    payment_terms_days smallint NOT NULL DEFAULT 0
        CHECK (payment_terms_days BETWEEN 0 AND 3650),
    notes text CHECK (notes IS NULL OR length(trim(notes)) <= 2000),
    is_active boolean NOT NULL DEFAULT true,
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT business_contacts_company_id_unique UNIQUE (company_id, id),
    CONSTRAINT business_contacts_supplier_no_credit_limit CHECK (
        contact_type = 'customer' OR credit_limit_minor = 0
    )
);

CREATE INDEX business_contacts_company_type_name_idx
    ON business_contacts (company_id, contact_type, lower(name), id);
CREATE INDEX business_contacts_company_creator_idx
    ON business_contacts (company_id, created_by, contact_type, lower(name), id);

CREATE TABLE business_contact_write_idempotency (
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    idempotency_key varchar(200) NOT NULL
        CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    request_hash char(64) NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    contact_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, idempotency_key),
    CONSTRAINT business_contact_write_contact_fk
        FOREIGN KEY (company_id, contact_id)
        REFERENCES business_contacts (company_id, id) ON DELETE RESTRICT
);
