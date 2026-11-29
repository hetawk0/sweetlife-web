CREATE TABLE stock_adjustments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    product_id uuid NOT NULL,
    location_id uuid NOT NULL,
    adjustment_date date NOT NULL,
    quantity_delta bigint NOT NULL
        CHECK (quantity_delta BETWEEN -1000000000 AND 1000000000 AND quantity_delta <> 0),
    reason text NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 500),
    status varchar(16) NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'approved')),
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    approved_by uuid REFERENCES users (id) ON DELETE RESTRICT,
    approved_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT stock_adjustments_company_id_unique UNIQUE (company_id, id),
    CONSTRAINT stock_adjustments_company_product_fk
        FOREIGN KEY (company_id, product_id)
        REFERENCES products (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT stock_adjustments_company_location_fk
        FOREIGN KEY (company_id, location_id)
        REFERENCES inventory_locations (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT stock_adjustments_approval_state_consistent
        CHECK ((status = 'draft' AND approved_by IS NULL AND approved_at IS NULL) OR
               (status = 'approved' AND approved_by IS NOT NULL AND approved_at IS NOT NULL))
);

CREATE INDEX stock_adjustments_company_date_idx
    ON stock_adjustments (company_id, adjustment_date DESC, id DESC);
CREATE INDEX stock_adjustments_company_location_date_idx
    ON stock_adjustments (company_id, location_id, adjustment_date DESC, id DESC);

CREATE TABLE stock_adjustment_write_idempotency (
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    idempotency_key varchar(200) NOT NULL
        CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    request_hash char(64) NOT NULL
        CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    adjustment_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, idempotency_key),
    CONSTRAINT stock_adjustment_write_idempotency_adjustment_fk
        FOREIGN KEY (company_id, adjustment_id)
        REFERENCES stock_adjustments (company_id, id) ON DELETE RESTRICT
);
