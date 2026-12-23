package tools

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/imankhadiv/f9s/internal/client"
	"github.com/imankhadiv/f9s/internal/config"
)

func statusClient(t *testing.T, path, body string, code int) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return client.New(config.Context{URL: srv.URL})
}

func TestJSONText(t *testing.T) {
	got, err := jsonText(map[string]int{"a": 1})
	if err != nil || got != "{\n  \"a\": 1\n}" {
		t.Fatalf("jsonText = %q, %v", got, err)
	}
	if _, err := jsonText(make(chan int)); err == nil {
		t.Fatal("expected an error for an unmarshalable value")
	}
}

func TestWaitForSavepoint(t *testing.T) {
	const p = "/jobs/j1/savepoints/r1"
	t.Run("completed returns the location", func(t *testing.T) {
		cl := statusClient(t, p, `{"status":{"id":"COMPLETED"},"operation":{"location":"s3://sp/1"}}`, 200)
		loc, err := waitForSavepoint(cl, "j1", "r1")
		if err != nil || loc != "s3://sp/1" {
			t.Fatalf("got %q, %v", loc, err)
		}
	})
	t.Run("completed with a failure cause is an error", func(t *testing.T) {
		cl := statusClient(t, p, `{"status":{"id":"COMPLETED"},"operation":{"failure-cause":{"class":"java.io.IOException"}}}`, 200)
		_, err := waitForSavepoint(cl, "j1", "r1")
		if err == nil || !strings.Contains(err.Error(), "java.io.IOException") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("REST error is propagated", func(t *testing.T) {
		cl := statusClient(t, p, `boom`, 500)
		if _, err := waitForSavepoint(cl, "j1", "r1"); err == nil {
			t.Fatal("expected an error")
		}
	})
}

func TestWaitForDisposal(t *testing.T) {
	const p = "/savepoint-disposal/r1"
	if err := waitForDisposal(statusClient(t, p, `{"status":{"id":"COMPLETED"}}`, 200), "r1"); err != nil {
		t.Fatalf("clean disposal: %v", err)
	}
	err := waitForDisposal(statusClient(t, p, `{"status":{"id":"COMPLETED"},"operation":{"failure-cause":{"class":"NoSuchFile"}}}`, 200), "r1")
	if err == nil || !strings.Contains(err.Error(), "NoSuchFile") {
		t.Fatalf("err = %v", err)
	}
	if err := waitForDisposal(statusClient(t, p, `x`, 500), "r1"); err == nil {
		t.Fatal("expected a REST error")
	}
}
