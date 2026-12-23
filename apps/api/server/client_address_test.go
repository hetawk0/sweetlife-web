package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUseForwardedAddress(t *testing.T) {
	for _, tc := range []struct {
		trusted bool
		header  string
		want    string
	}{
		{true, "203.0.113.7", "203.0.113.7"},
		{true, "not-an-ip", "192.0.2.1:1234"},
		{false, "203.0.113.7", "192.0.2.1:1234"},
	} {
		var got string
		handler := useForwardedAddress(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			got = r.RemoteAddr
		}), tc.trusted)
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("X-Real-Ip", tc.header)
		handler.ServeHTTP(httptest.NewRecorder(), request)
		if got != tc.want {
			t.Errorf("trusted=%v header=%q: got %q, want %q", tc.trusted, tc.header, got, tc.want)
		}
	}
}
