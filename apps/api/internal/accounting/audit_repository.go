package accounting

import (
	"context"
	"encoding/json"
	"fmt"
)

func (repo *Repository) RecordAccountExport(
	ctx context.Context,
	companyID, actorID string,
	audit AccountExportAudit,
) error {
	metadata, err := json.Marshal(map[string]any{
		"format": audit.Format,
		"filters": map[string]string{
			"search": audit.Search,
			"type":   audit.Type,
			"status": audit.Status,
		},
		"rowCount": audit.RowCount,
		"reason":   audit.Reason,
	})
	if err != nil {
		return fmt.Errorf("encode account export audit metadata: %w", err)
	}
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO audit_log (
			company_id, actor_user_id, action, entity_type, request_id, after_values
		)
		VALUES (
			$1, $2, 'accounting.accounts.exported', 'account', NULLIF($3, ''), $4::jsonb
		)
	`, companyID, actorID, audit.RequestID, string(metadata)); err != nil {
		return fmt.Errorf("record account export audit event: %w", err)
	}
	return nil
}
