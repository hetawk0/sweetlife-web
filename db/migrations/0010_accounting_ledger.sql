CREATE TYPE ledger_account_type AS ENUM (
    'asset',
    'liability',
    'equity',
    'income',
    'expense'
);

CREATE TABLE accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    code varchar(20) NOT NULL CHECK (code ~ '^[A-Za-z0-9.-]{1,20}$'),
    name text NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 120),
    account_type ledger_account_type NOT NULL,
    normal_balance text NOT NULL CHECK (normal_balance IN ('debit', 'credit')),
    parent_account_id uuid,
    is_system boolean NOT NULL DEFAULT false,
    is_active boolean NOT NULL DEFAULT true,
    created_by uuid REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT accounts_company_code_unique UNIQUE (company_id, code),
    CONSTRAINT accounts_company_id_unique UNIQUE (company_id, id),
    CONSTRAINT accounts_parent_same_company_fk
        FOREIGN KEY (company_id, parent_account_id)
        REFERENCES accounts (company_id, id) ON DELETE RESTRICT
);

CREATE INDEX accounts_company_type_code_idx
    ON accounts (company_id, account_type, code, id)
    WHERE is_active;

CREATE TABLE accounting_period_locks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    locked_from date NOT NULL,
    locked_through date NOT NULL,
    reason text NOT NULL CHECK (length(trim(reason)) BETWEEN 1 AND 500),
    locked_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    locked_at timestamptz NOT NULL DEFAULT now(),
    CHECK (locked_through >= locked_from),
    CONSTRAINT accounting_period_lock_company_id_unique UNIQUE (company_id, id)
);

CREATE TABLE journal_entries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES companies (id) ON DELETE RESTRICT,
    entry_date date NOT NULL,
    memo text NOT NULL CHECK (length(trim(memo)) BETWEEN 1 AND 500),
    source_type varchar(40) NOT NULL DEFAULT 'manual_journal',
    source_id uuid,
    idempotency_key varchar(200) NOT NULL CHECK (length(idempotency_key) BETWEEN 8 AND 200),
    request_hash char(64) NOT NULL CHECK (request_hash ~ '^[a-f0-9]{64}$'),
    reversal_of uuid,
    created_by uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT journal_entries_company_id_unique UNIQUE (company_id, id),
    CONSTRAINT journal_entries_idempotency_unique UNIQUE (company_id, idempotency_key),
    CONSTRAINT journal_entries_reversal_same_company_fk
        FOREIGN KEY (company_id, reversal_of)
        REFERENCES journal_entries (company_id, id) ON DELETE RESTRICT
);

CREATE UNIQUE INDEX journal_entries_source_unique
    ON journal_entries (company_id, source_type, source_id)
    WHERE source_id IS NOT NULL;

CREATE UNIQUE INDEX journal_entries_one_reversal_idx
    ON journal_entries (company_id, reversal_of)
    WHERE reversal_of IS NOT NULL;

CREATE INDEX journal_entries_company_date_idx
    ON journal_entries (company_id, entry_date DESC, id DESC);

CREATE TABLE journal_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL,
    journal_entry_id uuid NOT NULL,
    account_id uuid NOT NULL,
    line_number smallint NOT NULL CHECK (line_number BETWEEN 1 AND 100),
    description text CHECK (description IS NULL OR length(description) <= 300),
    currency char(3) NOT NULL CHECK (currency IN ('USD', 'LRD')),
    transaction_amount_minor bigint NOT NULL CHECK (
        transaction_amount_minor BETWEEN 1 AND 9000000000000000
    ),
    exchange_rate numeric(20, 10) NOT NULL CHECK (exchange_rate > 0),
    exchange_rate_source varchar(80),
    debit_minor bigint NOT NULL DEFAULT 0 CHECK (
        debit_minor BETWEEN 0 AND 9000000000000000
    ),
    credit_minor bigint NOT NULL DEFAULT 0 CHECK (
        credit_minor BETWEEN 0 AND 9000000000000000
    ),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT journal_lines_company_entry_line_unique
        UNIQUE (company_id, journal_entry_id, line_number),
    CONSTRAINT journal_lines_one_side_only CHECK (
        (debit_minor > 0 AND credit_minor = 0)
        OR (credit_minor > 0 AND debit_minor = 0)
    ),
    CONSTRAINT journal_lines_base_amount_matches_rate CHECK (
        round(transaction_amount_minor::numeric * exchange_rate)::bigint
        = debit_minor + credit_minor
    ),
    CONSTRAINT journal_lines_entry_same_company_fk
        FOREIGN KEY (company_id, journal_entry_id)
        REFERENCES journal_entries (company_id, id) ON DELETE RESTRICT,
    CONSTRAINT journal_lines_account_same_company_fk
        FOREIGN KEY (company_id, account_id)
        REFERENCES accounts (company_id, id) ON DELETE RESTRICT
);

CREATE INDEX journal_lines_company_account_idx
    ON journal_lines (company_id, account_id, journal_entry_id);

CREATE FUNCTION validate_journal_line_currency()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    company_currency char(3);
BEGIN
    SELECT base_currency
    INTO company_currency
    FROM companies
    WHERE id = NEW.company_id;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'journal company does not exist';
    END IF;

    IF NEW.currency = company_currency THEN
        IF NEW.exchange_rate <> 1 OR NEW.exchange_rate_source IS NOT NULL THEN
            RAISE EXCEPTION 'base-currency journal lines must use an exchange rate of one';
        END IF;
    ELSIF length(trim(COALESCE(NEW.exchange_rate_source, ''))) = 0 THEN
        RAISE EXCEPTION 'foreign-currency journal lines require an exchange-rate source';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER journal_lines_validate_currency
    BEFORE INSERT ON journal_lines
    FOR EACH ROW EXECUTE FUNCTION validate_journal_line_currency();

CREATE FUNCTION enforce_open_accounting_period()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM accounting_period_locks
        WHERE company_id = NEW.company_id
          AND NEW.entry_date BETWEEN locked_from AND locked_through
    ) THEN
        RAISE EXCEPTION 'journal entry date is in a locked accounting period'
            USING ERRCODE = '23514', CONSTRAINT = 'journal_entry_period_unlocked';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER journal_entries_require_open_period
    BEFORE INSERT ON journal_entries
    FOR EACH ROW EXECUTE FUNCTION enforce_open_accounting_period();

CREATE FUNCTION enforce_balanced_journal_entry()
RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
    target_entry_id uuid;
    line_count bigint;
    debit_total numeric;
    credit_total numeric;
BEGIN
    IF TG_TABLE_NAME = 'journal_entries' THEN
        target_entry_id := NEW.id;
    ELSE
        target_entry_id := NEW.journal_entry_id;
    END IF;

    SELECT count(*), COALESCE(sum(debit_minor), 0), COALESCE(sum(credit_minor), 0)
    INTO line_count, debit_total, credit_total
    FROM journal_lines
    WHERE journal_entry_id = target_entry_id;

    IF line_count < 2 OR debit_total <> credit_total THEN
        RAISE EXCEPTION 'journal entry must contain at least two balanced lines'
            USING ERRCODE = '23514', CONSTRAINT = 'journal_entry_balanced';
    END IF;

    RETURN NULL;
END;
$$;

CREATE CONSTRAINT TRIGGER journal_entries_must_balance
    AFTER INSERT ON journal_entries
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION enforce_balanced_journal_entry();

CREATE CONSTRAINT TRIGGER journal_lines_must_balance
    AFTER INSERT ON journal_lines
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION enforce_balanced_journal_entry();

CREATE FUNCTION prevent_journal_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'posted accounting journals are append-only';
END;
$$;

CREATE TRIGGER journal_entries_no_update_or_delete
    BEFORE UPDATE OR DELETE ON journal_entries
    FOR EACH ROW EXECUTE FUNCTION prevent_journal_mutation();

CREATE TRIGGER journal_lines_no_update_or_delete
    BEFORE UPDATE OR DELETE ON journal_lines
    FOR EACH ROW EXECUTE FUNCTION prevent_journal_mutation();

CREATE FUNCTION seed_water_default_accounts(target_company_id uuid)
RETURNS void
LANGUAGE sql
AS $$
    INSERT INTO accounts (
        company_id, code, name, account_type, normal_balance, is_system
    )
    SELECT target_company_id, defaults.code, defaults.name,
           defaults.account_type::ledger_account_type, defaults.normal_balance, true
    FROM (VALUES
        ('1000', 'Cash on hand', 'asset', 'debit'),
        ('1010', 'Bank accounts', 'asset', 'debit'),
        ('1020', 'Mobile-money wallets', 'asset', 'debit'),
        ('1100', 'Accounts receivable: customers', 'asset', 'debit'),
        ('1110', 'Agent receivables', 'asset', 'debit'),
        ('1200', 'Inventory: finished goods (warehouse)', 'asset', 'debit'),
        ('1210', 'Inventory: stock held by agents', 'asset', 'debit'),
        ('1220', 'Inventory: raw materials and packaging', 'asset', 'debit'),
        ('1500', 'Equipment and machinery', 'asset', 'debit'),
        ('1510', 'Vehicles', 'asset', 'debit'),
        ('1590', 'Accumulated depreciation', 'asset', 'credit'),
        ('2000', 'Accounts payable: suppliers', 'liability', 'credit'),
        ('2100', 'Customer deposits and prepayments', 'liability', 'credit'),
        ('2200', 'Tax payable', 'liability', 'credit'),
        ('3000', 'Owner capital', 'equity', 'credit'),
        ('3100', 'Retained earnings', 'equity', 'credit'),
        ('4000', 'Sales: mineral water', 'income', 'credit'),
        ('4100', 'Other income', 'income', 'credit'),
        ('4900', 'Sales returns and discounts', 'income', 'debit'),
        ('4950', 'Foreign exchange gain or loss', 'income', 'credit'),
        ('5000', 'Cost of goods sold', 'expense', 'debit'),
        ('5100', 'Production wastage and damaged stock', 'expense', 'debit'),
        ('6000', 'Salaries and wages', 'expense', 'debit'),
        ('6010', 'Agent commissions', 'expense', 'debit'),
        ('6100', 'Fuel and transport', 'expense', 'debit'),
        ('6200', 'Electricity and utilities', 'expense', 'debit'),
        ('6300', 'Rent', 'expense', 'debit'),
        ('6400', 'Repairs and maintenance', 'expense', 'debit'),
        ('6500', 'Depreciation', 'expense', 'debit'),
        ('6900', 'Other operating expenses', 'expense', 'debit')
    ) AS defaults(code, name, account_type, normal_balance)
    ON CONFLICT (company_id, code) DO NOTHING
$$;

CREATE FUNCTION seed_accounts_for_business_setup()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM seed_water_default_accounts(NEW.water_company_id);
    RETURN NEW;
END;
$$;

CREATE TRIGGER system_business_setup_seed_accounts
    AFTER INSERT ON system_business_setup
    FOR EACH ROW EXECUTE FUNCTION seed_accounts_for_business_setup();

SELECT seed_water_default_accounts(water_company_id)
FROM system_business_setup
WHERE id = true;
