package accounting

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/google/uuid"
)

const maxAccountBulkStatusCount = 200

func (service *Service) UpdateAccountStatuses(
	ctx context.Context,
	companyID, actorID, idempotencyKey, requestID string,
	input AccountBulkStatusInput,
) ([]Account, error) {
	if input.IsActive == nil {
		return nil, ErrInvalidRequest
	}
	accountIDs, requestHash, err := normalizeAccountStatusBatch(
		companyID, actorID, idempotencyKey, input.AccountIDs, *input.IsActive,
	)
	if err != nil {
		return nil, err
	}
	return service.store.UpdateAccountStatuses(
		ctx, companyID, actorID, idempotencyKey, requestID,
		requestHash, accountIDs, *input.IsActive,
	)
}

func normalizeAccountStatusBatch(
	companyID, actorID, idempotencyKey string,
	accountIDs []string,
	isActive bool,
) ([]string, string, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return nil, "", ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return nil, "", ErrInvalidRequest
	}
	if !idempotencyPattern.MatchString(idempotencyKey) ||
		len(accountIDs) == 0 || len(accountIDs) > maxAccountBulkStatusCount {
		return nil, "", ErrInvalidRequest
	}

	normalizedIDs := make([]string, 0, len(accountIDs))
	seen := make(map[string]struct{}, len(accountIDs))
	for _, accountID := range accountIDs {
		parsedID, err := uuid.Parse(accountID)
		if err != nil {
			return nil, "", ErrInvalidRequest
		}
		normalizedID := parsedID.String()
		if _, exists := seen[normalizedID]; exists {
			return nil, "", ErrInvalidRequest
		}
		seen[normalizedID] = struct{}{}
		normalizedIDs = append(normalizedIDs, normalizedID)
	}
	sort.Strings(normalizedIDs)

	payload, err := json.Marshal(struct {
		Operation  string   `json:"operation"`
		AccountIDs []string `json:"accountIds"`
		IsActive   bool     `json:"isActive"`
	}{
		Operation:  "bulk_account_status",
		AccountIDs: normalizedIDs,
		IsActive:   isActive,
	})
	if err != nil {
		return nil, "", fmt.Errorf("encode account status batch: %w", err)
	}
	return normalizedIDs, fmt.Sprintf("%x", sha256.Sum256(payload)), nil
}
