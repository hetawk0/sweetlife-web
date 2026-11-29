CREATE INDEX memberships_company_page_idx
    ON memberships (company_id, created_at DESC, user_id DESC);

CREATE INDEX user_invitations_company_pending_page_idx
    ON user_invitations (company_id, created_at DESC, id DESC)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;
