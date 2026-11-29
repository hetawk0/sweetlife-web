CREATE TABLE account_bulk_status_idempotency (
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    idempotency_key varchar(200) NOT NULL
        CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    request_hash char(64) NOT NULL
        CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    result jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, idempotency_key),
    CHECK (result IS NULL OR jsonb_typeof(result) = 'array')
);
