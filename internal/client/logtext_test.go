package client

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/imankhadiv/f9s/internal/config"
)

func TestLogTextEndpointsHitExpectedPaths(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path
		_, _ = w.Write([]byte("line1\nline2\n"))
	}))
	defer srv.Close()
	c := New(config.Context{URL: srv.URL})

	cases := []struct {
		name string
		call func() (string, error)
		path string
	}{
		{"TMLog", func() (string, error) { return c.TMLog("tm1") }, "/taskmanagers/tm1/log"},
		{"JMLog", func() (string, error) { return c.JMLog() }, "/jobmanager/log"},
		{"TMLogFile", func() (string, error) { return c.TMLogFile("tm1", "a.log") }, "/taskmanagers/tm1/logs/a.log"},
		{"JMLogFile", func() (string, error) { return c.JMLogFile("b.log") }, "/jobmanager/logs/b.log"},
		{"TMStdout", func() (string, error) { return c.TMStdout("tm1") }, "/taskmanagers/tm1/stdout"},
		{"JMStdout", func() (string, error) { return c.JMStdout() }, "/jobmanager/stdout"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got = ""
			body, err := tc.call()
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.path {
				t.Errorf("path = %q, want %q", got, tc.path)
			}
			if body != "line1\nline2\n" {
				t.Errorf("body = %q", body)
			}
		})
	}
}

func TestGetTextNon200IsError(t *testing.T) {
	srv := serve(404, "nope")
	defer srv.Close()
	_, err := New(config.Context{URL: srv.URL}).JMLog()
	if err == nil || !strings.Contains(err.Error(), "/jobmanager/log") || !strings.Contains(err.Error(), "404") {
		t.Fatalf("err = %v, want mention of path and 404", err)
	}
}

func TestGetTextCapsAtTwoMiB(t *testing.T) {
	srv := serve(200, strings.Repeat("x", 3<<20))
	defer srv.Close()
	body, err := New(config.Context{URL: srv.URL}).JMStdout()
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != 2<<20 {
		t.Fatalf("len = %d, want %d", len(body), 2<<20)
	}
}

func TestGetTextSendsConfiguredHeaders(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	c := New(config.Context{URL: srv.URL, Auth: config.Auth{Type: "bearer", Token: "example-token"}})
	if _, err := c.JMLog(); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer example-token" {
		t.Fatalf("Authorization = %q, want bearer token on text endpoint", auth)
	}
}

func TestClientErrorUnwrap(t *testing.T) {
	inner := errors.New("boom")
	ce := &ClientError{Kind: KindServer, Op: "GET /x", Err: inner}
	if !errors.Is(ce, inner) {
		t.Fatalf("errors.Is should see the wrapped error")
	}
}
