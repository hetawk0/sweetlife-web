CREATE TABLE products (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    sku varchar(40) NOT NULL CHECK (sku ~ '^[A-Z0-9][A-Z0-9._-]{0,39}$'),
    name text NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 160),
    package_size varchar(80) NOT NULL CHECK (length(trim(package_size)) BETWEEN 1 AND 80),
    unit varchar(40) NOT NULL CHECK (length(trim(unit)) BETWEEN 1 AND 40),
    price_usd_minor bigint CHECK (price_usd_minor BETWEEN 0 AND 9000000000000000),
    price_lrd_minor bigint CHECK (price_lrd_minor BETWEEN 0 AND 9000000000000000),
    unit_cost_minor bigint CHECK (unit_cost_minor BETWEEN 0 AND 9000000000000000),
    is_active boolean NOT NULL DEFAULT true,
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT products_company_id_unique UNIQUE (company_id, id)
);

CREATE UNIQUE INDEX products_company_sku_unique
    ON products (company_id, sku);

CREATE INDEX products_company_catalog_idx
    ON products (company_id, sku, id);

CREATE TABLE product_write_idempotency (
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    idempotency_key varchar(200) NOT NULL
        CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    request_hash char(64) NOT NULL
        CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    product_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, idempotency_key),
    CONSTRAINT product_write_idempotency_product_fk
        FOREIGN KEY (company_id, product_id)
        REFERENCES products (company_id, id) ON DELETE RESTRICT
);
