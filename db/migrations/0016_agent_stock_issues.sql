ALTER TABLE inventory_movements
    DROP CONSTRAINT inventory_movements_source_unique;

ALTER TABLE inventory_movements
    ADD CONSTRAINT inventory_movements_source_product_unique
    UNIQUE (company_id, source_type, source_id, movement_type, product_id);

CREATE TABLE agent_stock_issues (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    agent_user_id uuid NOT NULL,
    location_id uuid NOT NULL,
    issue_date date NOT NULL,
    status varchar(24) NOT NULL DEFAULT 'awaiting_receipt'
        CHECK (status IN ('awaiting_receipt', 'received', 'received_variance')),
    issued_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    received_by uuid REFERENCES users (id) ON DELETE RESTRICT,
    received_at timestamptz,
    receipt_variance_reason text
        CHECK (receipt_variance_reason IS NULL OR length(trim(receipt_variance_reason)) BETWEEN 1 AND 500),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agent_stock_issues_company_id_unique UNIQUE (company_id, id),
    CONSTRAINT agent_stock_issues_agent_membership_fk
        FOREIGN KEY (company_id, agent_user_id)
        REFERENCES memberships (company_id, user_id) ON DELETE RESTRICT,
    CONSTRAINT agent_stock_issues_company_location_fk
        FOREIGN KEY (company_id, location_id)
        REFERENCES inventory_locations (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT agent_stock_issues_receipt_state_consistent CHECK (
        (status = 'awaiting_receipt' AND received_by IS NULL AND received_at IS NULL
            AND receipt_variance_reason IS NULL)
        OR (status = 'received' AND received_by IS NOT NULL AND received_at IS NOT NULL
            AND receipt_variance_reason IS NULL)
        OR (status = 'received_variance' AND received_by IS NOT NULL AND received_at IS NOT NULL
            AND receipt_variance_reason IS NOT NULL)
    )
);

CREATE INDEX agent_stock_issues_company_date_idx
    ON agent_stock_issues (company_id, issue_date DESC, id DESC);
CREATE INDEX agent_stock_issues_company_agent_date_idx
    ON agent_stock_issues (company_id, agent_user_id, issue_date DESC, id DESC);
CREATE INDEX agent_stock_issues_company_status_date_idx
    ON agent_stock_issues (company_id, status, issue_date DESC, id DESC);

CREATE TABLE agent_stock_issue_lines (
    company_id uuid NOT NULL,
    issue_id uuid NOT NULL,
    product_id uuid NOT NULL,
    issued_quantity bigint NOT NULL CHECK (issued_quantity BETWEEN 1 AND 1000000000),
    received_quantity bigint CHECK (
        received_quantity IS NULL OR received_quantity BETWEEN 0 AND issued_quantity
    ),
    PRIMARY KEY (company_id, issue_id, product_id),
    CONSTRAINT agent_stock_issue_lines_issue_fk
        FOREIGN KEY (company_id, issue_id)
        REFERENCES agent_stock_issues (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT agent_stock_issue_lines_product_fk
        FOREIGN KEY (company_id, product_id)
        REFERENCES products (company_id, id) ON DELETE RESTRICT
);

CREATE TABLE agent_stock_issue_write_idempotency (
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    idempotency_key varchar(200) NOT NULL
        CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    request_hash char(64) NOT NULL
        CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    issue_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, idempotency_key),
    CONSTRAINT agent_stock_issue_write_issue_fk
        FOREIGN KEY (company_id, issue_id)
        REFERENCES agent_stock_issues (company_id, id) ON DELETE RESTRICT
);

CREATE TABLE agent_stock_movements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    agent_user_id uuid NOT NULL,
    product_id uuid NOT NULL,
    source_type varchar(32) NOT NULL
        CHECK (source_type IN ('issue_receipt', 'sale', 'return', 'adjustment')),
    source_id uuid NOT NULL,
    movement_type varchar(32) NOT NULL
        CHECK (movement_type IN ('receipt', 'sale', 'return', 'damage', 'adjustment')),
    quantity_delta bigint NOT NULL CHECK (quantity_delta <> 0),
    occurred_on date NOT NULL,
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT agent_stock_movements_company_agent_fk
        FOREIGN KEY (company_id, agent_user_id)
        REFERENCES memberships (company_id, user_id) ON DELETE RESTRICT,
    CONSTRAINT agent_stock_movements_company_product_fk
        FOREIGN KEY (company_id, product_id)
        REFERENCES products (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT agent_stock_movements_source_unique
        UNIQUE (company_id, source_type, source_id, movement_type, product_id)
);

CREATE INDEX agent_stock_movements_company_agent_product_idx
    ON agent_stock_movements (company_id, agent_user_id, product_id);
