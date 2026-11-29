package httpapi

import (
	"net/url"
	"reflect"
	"testing"
)

func TestParsePageQueryDefaultsAndBounds(t *testing.T) {
	tests := []struct {
		name      string
		query     url.Values
		wantLimit int
		wantError bool
	}{
		{name: "default", query: url.Values{}, wantLimit: DefaultPageLimit},
		{name: "valid maximum", query: url.Values{"limit": {"100"}}, wantLimit: MaxPageLimit},
		{name: "blank limit", query: url.Values{"limit": {""}}, wantError: true},
		{name: "zero", query: url.Values{"limit": {"0"}}, wantError: true},
		{name: "over maximum", query: url.Values{"limit": {"101"}}, wantError: true},
		{name: "non-numeric", query: url.Values{"limit": {"many"}}, wantError: true},
		{name: "duplicate", query: url.Values{"limit": {"10", "20"}}, wantError: true},
		{name: "blank cursor", query: url.Values{"cursor": {"  "}}, wantError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			page, err := ParsePageQuery(test.query)
			if (err != nil) != test.wantError {
				t.Fatalf("expected error %t, got %v", test.wantError, err)
			}
			if err == nil && page.Limit != test.wantLimit {
				t.Fatalf("expected limit %d, got %d", test.wantLimit, page.Limit)
			}
		})
	}
}

func TestParsePageQueryWithMaxSupportsTwoHundredRows(t *testing.T) {
	t.Parallel()

	page, err := ParsePageQueryWithMax(
		url.Values{"limit": {"200"}}, MaxExtendedPageLimit,
	)
	if err != nil || page.Limit != MaxExtendedPageLimit {
		t.Fatalf("extended page query = %#v, error = %v", page, err)
	}
	if _, err := ParsePageQueryWithMax(
		url.Values{"limit": {"201"}}, MaxExtendedPageLimit,
	); err == nil {
		t.Fatal("limit above the configured maximum was accepted")
	}
	if _, err := ParsePageQueryWithMax(url.Values{}, MaxExtendedPageLimit+1); err == nil {
		t.Fatal("unsupported page limit configuration was accepted")
	}
}

func TestNewPageUsesLastReturnedItemForCursor(t *testing.T) {
	t.Parallel()

	rows := []string{"a", "b", "c"}
	page, err := NewPage(rows, 2, func(item string) string { return item })
	if err != nil {
		t.Fatalf("build page: %v", err)
	}
	if !reflect.DeepEqual(page.Items, []string{"a", "b"}) {
		t.Fatalf("expected first two items, got %#v", page.Items)
	}
	if page.Page.NextCursor == nil || *page.Page.NextCursor != "b" {
		t.Fatalf("expected next cursor for last returned item b, got %#v", page.Page.NextCursor)
	}
}

func TestNewPageReturnsNullCursorWhenThereIsNoNextPage(t *testing.T) {
	t.Parallel()

	page, err := NewPage([]string{"a"}, 2, func(item string) string { return item })
	if err != nil {
		t.Fatalf("build page: %v", err)
	}
	if page.Page.NextCursor != nil {
		t.Fatalf("expected null next cursor, got %q", *page.Page.NextCursor)
	}
}
