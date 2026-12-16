package client

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/imankhadiv/f9s/internal/config"
)

func TestUploadJarSendsMultipartAndReturnsBasename(t *testing.T) {
	dir := t.TempDir()
	jar := filepath.Join(dir, "job.jar")
	if err := os.WriteFile(jar, []byte("PK-fake-jar"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/jars/upload" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
			return
		}
		f, hdr, err := r.FormFile("jarfile")
		if err != nil {
			t.Errorf("jarfile part: %v", err)
			return
		}
		defer f.Close()
		b, _ := io.ReadAll(f)
		if hdr.Filename != "job.jar" || string(b) != "PK-fake-jar" {
			t.Errorf("part = %q %q", hdr.Filename, b)
		}
		_, _ = w.Write([]byte(`{"filename":"/tmp/flink-web-upload/abc_job.jar","status":"success"}`))
	}))
	defer srv.Close()

	id, err := New(config.Context{URL: srv.URL}).UploadJar(jar)
	if err != nil {
		t.Fatal(err)
	}
	if id != "abc_job.jar" {
		t.Fatalf("id = %q, want abc_job.jar", id)
	}
}

func TestUploadJarErrors(t *testing.T) {
	c := New(config.Context{URL: "http://127.0.0.1:1"})
	if _, err := c.UploadJar(filepath.Join(t.TempDir(), "missing.jar")); err == nil {
		t.Fatal("want error for a missing local file")
	}

	jar := filepath.Join(t.TempDir(), "job.jar")
	if err := os.WriteFile(jar, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "jar too large", http.StatusRequestEntityTooLarge)
	}))
	defer srv.Close()
	_, err := New(config.Context{URL: srv.URL}).UploadJar(jar)
	if err == nil || !strings.Contains(err.Error(), "jar too large") || !strings.Contains(err.Error(), "job.jar") {
		t.Fatalf("err = %v, want server message and jar name", err)
	}
}

func TestDeleteJarUsesDelete(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	if err := New(config.Context{URL: srv.URL}).DeleteJar("abc_job.jar"); err != nil {
		t.Fatal(err)
	}
	if got != "DELETE /jars/abc_job.jar" {
		t.Fatalf("request = %q", got)
	}
}

const vertexMetricsPath = "/jobs/j1/vertices/v1/subtasks/metrics"

func metricsServer(t *testing.T, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != vertexMetricsPath {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(config.Context{URL: srv.URL})
}

func TestVertexRatesSumsAndMarksMissingAsMinusOne(t *testing.T) {
	c := metricsServer(t, `[{"id":"numRecordsInPerSecond","sum":120.5},{"id":"numRecordsOutPerSecond"}]`)
	in, out, err := c.VertexRates("j1", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if in != 120.5 || out != -1 {
		t.Fatalf("in=%v out=%v, want 120.5 / -1", in, out)
	}
}

func TestVertexInOutRates(t *testing.T) {
	c := metricsServer(t, `[
		{"id":"numRecordsInPerSecond","sum":10},{"id":"numBytesInPerSecond","sum":2048},
		{"id":"numRecordsOutPerSecond","sum":7},{"id":"numBytesOutPerSecond","sum":512}]`)
	recs, bytes, err := c.VertexInRates("j1", "v1")
	if err != nil || recs != 10 || bytes != 2048 {
		t.Fatalf("in = %v %v %v", recs, bytes, err)
	}
	recs, bytes, err = c.VertexOutRates("j1", "v1")
	if err != nil || recs != 7 || bytes != 512 {
		t.Fatalf("out = %v %v %v", recs, bytes, err)
	}
}

func TestVertexRatesErrorReturnsMinusOne(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := New(config.Context{URL: srv.URL})
	if in, out, err := c.VertexRates("j1", "v1"); err == nil || in != -1 || out != -1 {
		t.Fatalf("VertexRates = %v %v %v", in, out, err)
	}
	if r, b, err := c.VertexInRates("j1", "v1"); err == nil || r != -1 || b != -1 {
		t.Fatalf("VertexInRates = %v %v %v", r, b, err)
	}
}

func TestVertexWatermarkIgnoresNoWatermarkAndTakesMin(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/jobs/j1/vertices/v1/watermarks" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"id":"0.currentInputWatermark","value":"1700000005000"},
			{"id":"1.currentInputWatermark","value":"-9223372036854775808"},
			{"id":"2.currentInputWatermark","value":"1700000001000"},
			{"id":"3.currentInputWatermark","value":"not-a-number"}]`))
	}))
	defer srv.Close()
	wm, err := New(config.Context{URL: srv.URL}).VertexWatermark("j1", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if wm != 1700000001000 {
		t.Fatalf("wm = %d, want 1700000001000", wm)
	}
}

func TestVertexWatermarkNoneYetIsZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"0.currentInputWatermark","value":"-9223372036854775808"}]`))
	}))
	defer srv.Close()
	wm, err := New(config.Context{URL: srv.URL}).VertexWatermark("j1", "v1")
	if err != nil || wm != 0 {
		t.Fatalf("wm = %d err = %v, want 0 nil", wm, err)
	}
}

func TestVertexWatermarkDetailWithoutSourceMetrics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobs/j1/vertices/v1/watermarks":
			_, _ = w.Write([]byte(`[{"id":"0.currentInputWatermark","value":"1700000000000"},
				{"id":"1.currentInputWatermark","value":"-9223372036854775808"}]`))
		case vertexMetricsPath:
			_, _ = w.Write([]byte(`[{"id":"numRecordsInPerSecond"}]`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	d, err := New(config.Context{URL: srv.URL}).VertexWatermarkDetail("j1", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Subtasks) != 1 || d.Subtasks[0] != 1700000000000 {
		t.Fatalf("subtasks = %v", d.Subtasks)
	}
	if d.SourceIdle != -1 || d.OutputWM != 0 {
		t.Fatalf("source fields = %d %d, want -1 0 for a non-source", d.SourceIdle, d.OutputWM)
	}
}
