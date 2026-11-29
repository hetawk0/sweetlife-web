CREATE TABLE inventory_locations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    name varchar(120) NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 120),
    is_active boolean NOT NULL DEFAULT true,
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT inventory_locations_company_id_unique UNIQUE (company_id, id)
);

CREATE UNIQUE INDEX inventory_locations_company_name_unique
    ON inventory_locations (company_id, lower(name));

CREATE TABLE inventory_location_idempotency (
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    idempotency_key varchar(200) NOT NULL
        CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    request_hash char(64) NOT NULL
        CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    location_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, idempotency_key),
    CONSTRAINT inventory_location_idempotency_location_fk
        FOREIGN KEY (company_id, location_id)
        REFERENCES inventory_locations (company_id, id) ON DELETE RESTRICT
);

CREATE TABLE production_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    product_id uuid NOT NULL,
    location_id uuid NOT NULL,
    production_date date NOT NULL,
    quantity_produced bigint NOT NULL CHECK (quantity_produced BETWEEN 1 AND 1000000000),
    quantity_wasted bigint NOT NULL DEFAULT 0
        CHECK (quantity_wasted BETWEEN 0 AND 1000000000),
    waste_reason text CHECK (waste_reason IS NULL OR length(trim(waste_reason)) BETWEEN 1 AND 500),
    batch_reference varchar(120) CHECK (batch_reference IS NULL OR length(trim(batch_reference)) BETWEEN 1 AND 120),
    responsible_person varchar(160) NOT NULL
        CHECK (length(trim(responsible_person)) BETWEEN 1 AND 160),
    notes text CHECK (notes IS NULL OR length(notes) <= 2000),
    status varchar(16) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'approved')),
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    approved_by uuid REFERENCES users (id) ON DELETE RESTRICT,
    approved_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT production_runs_company_id_unique UNIQUE (company_id, id),
    CONSTRAINT production_runs_company_product_fk
        FOREIGN KEY (company_id, product_id)
        REFERENCES products (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT production_runs_company_location_fk
        FOREIGN KEY (company_id, location_id)
        REFERENCES inventory_locations (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT production_runs_waste_not_above_output
        CHECK (quantity_wasted <= quantity_produced),
    CONSTRAINT production_runs_waste_reason_required
        CHECK ((quantity_wasted = 0 AND waste_reason IS NULL) OR
               (quantity_wasted > 0 AND waste_reason IS NOT NULL)),
    CONSTRAINT production_runs_approval_state_consistent
        CHECK ((status = 'draft' AND approved_by IS NULL AND approved_at IS NULL) OR
               (status = 'approved' AND approved_by IS NOT NULL AND approved_at IS NOT NULL))
);

CREATE INDEX production_runs_company_date_idx
    ON production_runs (company_id, production_date DESC, id DESC);
CREATE INDEX production_runs_company_location_date_idx
    ON production_runs (company_id, location_id, production_date DESC, id DESC);

CREATE TABLE production_write_idempotency (
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    idempotency_key varchar(200) NOT NULL
        CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    request_hash char(64) NOT NULL
        CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    production_run_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, idempotency_key),
    CONSTRAINT production_write_idempotency_run_fk
        FOREIGN KEY (company_id, production_run_id)
        REFERENCES production_runs (company_id, id) ON DELETE RESTRICT
);

CREATE TABLE inventory_movements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    location_id uuid NOT NULL,
    product_id uuid NOT NULL,
    source_type varchar(32) NOT NULL
        CHECK (source_type IN ('production', 'adjustment', 'agent_issue', 'agent_return', 'direct_sale', 'damage', 'transfer')),
    source_id uuid NOT NULL,
    movement_type varchar(32) NOT NULL
        CHECK (movement_type IN ('production_in', 'production_waste', 'adjustment', 'agent_issue', 'agent_return', 'direct_sale', 'damage', 'transfer_in', 'transfer_out')),
    quantity_delta bigint NOT NULL CHECK (quantity_delta <> 0),
    occurred_on date NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT inventory_movements_company_location_fk
        FOREIGN KEY (company_id, location_id)
        REFERENCES inventory_locations (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT inventory_movements_company_product_fk
        FOREIGN KEY (company_id, product_id)
        REFERENCES products (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT inventory_movements_source_unique
        UNIQUE (company_id, source_type, source_id, movement_type)
);

CREATE INDEX inventory_movements_company_location_product_idx
    ON inventory_movements (company_id, location_id, product_id);
