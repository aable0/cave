package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestHealthcheckPort(t *testing.T) {
	cases := []struct {
		env     string
		want    int
		wantErr bool
	}{
		{"", 8080, false},
		{"9090", 9090, false},
		{"0", 0, true},
		{"70000", 0, true},
		{"http", 0, true},
	}
	for _, tc := range cases {
		got, err := healthcheckPort(func(string) string { return tc.env })
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("PORT=%q: got (%d, %v), want (%d, error=%v)", tc.env, got, err, tc.want, tc.wantErr)
		}
	}
}

func portOf(t *testing.T, srv *httptest.Server) int {
	t.Helper()
	_, raw, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatal(err)
	}
	return port
}

func TestRunHealthcheck(t *testing.T) {
	status := http.StatusOK
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(status)
	}))
	port := portOf(t, srv)

	if err := runHealthcheck(context.Background(), port); err != nil {
		t.Fatalf("healthy server: %v", err)
	}
	if gotPath != "/api/health" {
		t.Errorf("probed %q, want /api/health", gotPath)
	}

	status = http.StatusServiceUnavailable
	if err := runHealthcheck(context.Background(), port); err == nil {
		t.Error("a 503 must fail the probe")
	}

	srv.Close()
	if err := runHealthcheck(context.Background(), port); err == nil {
		t.Error("a stopped server must fail the probe")
	}
}
