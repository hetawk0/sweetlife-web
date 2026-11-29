package httpapi

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

const (
	DefaultPageLimit     = 50
	MaxPageLimit         = 100
	MaxExtendedPageLimit = 200
	maxCursorLength      = 2048
)

type PageQuery struct {
	Limit  int
	Cursor string
}

type PageInfo struct {
	Limit      int     `json:"limit"`
	NextCursor *string `json:"nextCursor"`
}

type PageResponse[T any] struct {
	Items []T      `json:"items"`
	Page  PageInfo `json:"page"`
}

func ParsePageQuery(values url.Values) (PageQuery, error) {
	return ParsePageQueryWithMax(values, MaxPageLimit)
}

func ParsePageQueryWithMax(values url.Values, maxLimit int) (PageQuery, error) {
	if maxLimit < 1 || maxLimit > MaxExtendedPageLimit {
		return PageQuery{}, errors.New("page limit configuration is invalid")
	}
	limitValue, err := singleQueryValue(values, "limit")
	if err != nil {
		return PageQuery{}, err
	}

	limit := DefaultPageLimit
	if _, provided := values["limit"]; provided {
		if strings.TrimSpace(limitValue) == "" {
			return PageQuery{}, errors.New("limit must not be blank")
		}
		limit, err = strconv.Atoi(limitValue)
		if err != nil || limit < 1 || limit > maxLimit {
			return PageQuery{}, fmt.Errorf("limit must be an integer between 1 and %d", maxLimit)
		}
	}

	cursor, err := singleQueryValue(values, "cursor")
	if err != nil {
		return PageQuery{}, err
	}
	if _, provided := values["cursor"]; provided && strings.TrimSpace(cursor) == "" {
		return PageQuery{}, errors.New("cursor must not be blank")
	}
	if len(cursor) > maxCursorLength {
		return PageQuery{}, errors.New("cursor is too long")
	}

	return PageQuery{Limit: limit, Cursor: cursor}, nil
}

func NewPage[T any](items []T, limit int, cursorFor func(T) string) (PageResponse[T], error) {
	if limit < 1 || limit > MaxPageLimit {
		return PageResponse[T]{}, fmt.Errorf("limit must be between 1 and %d", MaxPageLimit)
	}

	nextCursor := (*string)(nil)
	if len(items) > limit {
		if cursorFor == nil {
			return PageResponse[T]{}, errors.New("cursor function is required for a page with more results")
		}
		items = items[:limit]
		cursor := cursorFor(items[len(items)-1])
		if cursor == "" {
			return PageResponse[T]{}, errors.New("cursor function returned an empty cursor")
		}
		nextCursor = &cursor
	}
	if items == nil {
		items = make([]T, 0)
	}

	return PageResponse[T]{
		Items: items,
		Page:  PageInfo{Limit: limit, NextCursor: nextCursor},
	}, nil
}

func singleQueryValue(values url.Values, key string) (string, error) {
	matches, ok := values[key]
	if !ok {
		return "", nil
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("%s must be provided at most once", key)
	}
	return matches[0], nil
}
