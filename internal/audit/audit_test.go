package audit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditAppend(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	Append(Record{Context: "prod", Action: "cancel", Target: "job-1", Result: "ok", Source: "tui"})
	Append(Record{Context: "prod", Action: "savepoint", Target: "job-2", Result: "ok", Source: "mcp"})
	data, err := os.ReadFile(filepath.Join(dir, "f9s", "audit", "prod.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Count(strings.TrimSpace(string(data)), "\n") + 1
	if lines != 2 {
		t.Fatalf("want 2 audit lines, got %d", lines)
	}
	if !strings.Contains(string(data), `"action":"cancel"`) || !strings.Contains(string(data), `"source":"mcp"`) {
		t.Fatalf("audit content wrong:\n%s", data)
	}
	// records auto-fill a user
	if !strings.Contains(string(data), `"user":`) {
		t.Error("audit record missing auto-filled user")
	}
}

func TestListRoundTripOldestFirst(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	Append(Record{Context: "prod", Action: "cancel", Target: "job-1", Result: "ok", Source: "tui", User: "alice"})
	Append(Record{Context: "prod", Action: "savepoint", Target: "job-2", Result: "boom", Source: "mcp", Params: map[string]string{"dir": "/sp"}})
	got, err := List("prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 records, got %d", len(got))
	}
	if got[0].Action != "cancel" || got[0].User != "alice" || got[1].Action != "savepoint" {
		t.Fatalf("order/fields wrong: %+v", got)
	}
	if got[1].Params["dir"] != "/sp" || got[1].Result != "boom" || got[1].Time.IsZero() {
		t.Fatalf("params/result/time not preserved: %+v", got[1])
	}
}

func TestListMissingContextIsEmpty(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	got, err := List("never-written")
	if err != nil || got != nil {
		t.Fatalf("want nil,nil for missing trail; got %v, %v", got, err)
	}
}

func TestListSkipsMalformedLines(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	Append(Record{Context: "dev", Action: "cancel", Target: "j1", Result: "ok", Source: "tui"})
	p := filepath.Join(base, "f9s", "audit", "dev.jsonl")
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("not json\n\n{\"truncated\":\n")
	f.Close()
	Append(Record{Context: "dev", Action: "rescale", Target: "j2", Result: "ok", Source: "tui"})
	got, err := List("dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Action != "cancel" || got[1].Action != "rescale" {
		t.Fatalf("malformed lines should be skipped, got %+v", got)
	}
}

func TestListReadErrorIsReported(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	// a directory where the trail file should be makes ReadFile fail with a
	// non-NotExist error
	if err := os.MkdirAll(filepath.Join(base, "f9s", "audit", "bad.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := List("bad"); err == nil {
		t.Fatal("want an error when the trail cannot be read")
	}
}

func TestDirFallsBackToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	want := filepath.Join(home, ".local", "share", "f9s", "audit")
	if got := dir(); got != want {
		t.Fatalf("dir() = %q, want %q", got, want)
	}
}
