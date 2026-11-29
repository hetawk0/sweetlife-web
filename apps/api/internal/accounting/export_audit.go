package accounting

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

func (service *Service) RecordAccountExport(
	ctx context.Context,
	companyID, actorID string,
	audit AccountExportAudit,
) error {
	if _, err := uuid.Parse(companyID); err != nil {
		return ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return ErrInvalidRequest
	}
	search, accountType, status, err := normalizeAccountFilters(
		companyID, audit.Search, audit.Type, audit.Status,
	)
	if err != nil {
		return err
	}
	reason := strings.TrimSpace(audit.Reason)
	if audit.Format != accountExportCSV && audit.Format != accountExportXLSX {
		return ErrInvalidRequest
	}
	if audit.RowCount < 0 || audit.RowCount > maxAccountExportRows ||
		!utf8.ValidString(reason) || utf8.RuneCountInString(reason) < 3 ||
		utf8.RuneCountInString(reason) > 500 || strings.ContainsAny(reason, "\x00\r\n") {
		return ErrInvalidRequest
	}
	audit.Search = search
	audit.Type = accountType
	audit.Status = status
	audit.Reason = reason
	audit.RequestID = strings.TrimSpace(audit.RequestID)
	if len(audit.RequestID) > 128 || strings.ContainsAny(audit.RequestID, "\x00\r\n") {
		return ErrInvalidRequest
	}
	return service.store.RecordAccountExport(ctx, companyID, actorID, audit)
}
