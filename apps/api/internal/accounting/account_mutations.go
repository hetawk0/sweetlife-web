package accounting

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

func (service *Service) CreateAccount(
	ctx context.Context,
	companyID, actorID, idempotencyKey, requestID string,
	input AccountCreateInput,
) (Account, error) {
	write, requestHash, err := normalizeAccountWrite(
		companyID, actorID, "", idempotencyKey, "create", input, true,
	)
	if err != nil {
		return Account{}, err
	}
	return service.store.CreateAccount(
		ctx, companyID, actorID, idempotencyKey, requestID, requestHash, write,
	)
}

func (service *Service) UpdateAccount(
	ctx context.Context,
	companyID, actorID, accountID, idempotencyKey, requestID string,
	input AccountUpdateInput,
) (Account, error) {
	if input.IsActive == nil {
		return Account{}, ErrInvalidRequest
	}
	write, requestHash, err := normalizeAccountWrite(
		companyID, actorID, accountID, idempotencyKey, "update",
		input.AccountCreateInput, *input.IsActive,
	)
	if err != nil {
		return Account{}, err
	}
	return service.store.UpdateAccount(
		ctx, companyID, actorID, accountID, idempotencyKey, requestID, requestHash, write,
	)
}

func normalizeAccountWrite(
	companyID, actorID, accountID, idempotencyKey, operation string,
	input AccountCreateInput,
	isActive bool,
) (AccountWrite, string, error) {
	if _, err := uuid.Parse(companyID); err != nil {
		return AccountWrite{}, "", ErrInvalidRequest
	}
	if _, err := uuid.Parse(actorID); err != nil {
		return AccountWrite{}, "", ErrInvalidRequest
	}
	if accountID != "" {
		parsedID, err := uuid.Parse(accountID)
		if err != nil {
			return AccountWrite{}, "", ErrInvalidRequest
		}
		accountID = parsedID.String()
	}
	if !idempotencyPattern.MatchString(idempotencyKey) {
		return AccountWrite{}, "", ErrInvalidRequest
	}

	input.Code = strings.ToUpper(strings.TrimSpace(input.Code))
	input.Name = strings.TrimSpace(input.Name)
	input.Type = strings.ToLower(strings.TrimSpace(input.Type))
	input.NormalBalance = strings.ToLower(strings.TrimSpace(input.NormalBalance))
	input.ParentAccountID = strings.TrimSpace(input.ParentAccountID)
	if !accountCodePattern.MatchString(input.Code) ||
		input.Name == "" || utf8.RuneCountInString(input.Name) > 120 ||
		!utf8.ValidString(input.Name) || strings.ContainsAny(input.Name, "\x00\r\n") ||
		!validAccountType(input.Type) ||
		(input.NormalBalance != "debit" && input.NormalBalance != "credit") {
		return AccountWrite{}, "", ErrInvalidRequest
	}
	if input.ParentAccountID != "" {
		parentID, err := uuid.Parse(input.ParentAccountID)
		if err != nil {
			return AccountWrite{}, "", ErrInvalidRequest
		}
		input.ParentAccountID = parentID.String()
	}

	write := AccountWrite{
		Code:            input.Code,
		Name:            input.Name,
		Type:            input.Type,
		NormalBalance:   input.NormalBalance,
		ParentAccountID: input.ParentAccountID,
		IsActive:        isActive,
	}
	payload, err := json.Marshal(struct {
		Operation string       `json:"operation"`
		AccountID string       `json:"accountId"`
		Account   AccountWrite `json:"account"`
	}{Operation: operation, AccountID: accountID, Account: write})
	if err != nil {
		return AccountWrite{}, "", fmt.Errorf("encode account mutation: %w", err)
	}
	return write, fmt.Sprintf("%x", sha256.Sum256(payload)), nil
}
