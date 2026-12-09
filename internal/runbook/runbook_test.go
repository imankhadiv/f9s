package runbook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMatchInject(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "oom.md"), []byte(`---
job: "payments-*"
exception: "OutOfMemory"
---
Check TM heap headroom before suggesting rescale.`), 0o644)
	os.WriteFile(filepath.Join(dir, "all.md"), []byte("Always check checkpoint health first."), 0o644)

	books := Load(dir)
	if len(books) != 2 {
		t.Fatalf("want 2 runbooks, got %d", len(books))
	}
	m := Match(books, "payments-enricher", "java.lang.OutOfMemoryError: heap", "")
	if len(m) != 2 {
		t.Fatalf("both should match, got %d", len(m))
	}
	m = Match(books, "other-job", "clean evidence", "")
	if len(m) != 1 || m[0].Name != "all" {
		t.Fatalf("only the catch-all should match, got %+v", m)
	}
}

func TestDirHonoursXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if got, want := Dir(), filepath.Join("/xdg", "f9s", "runbooks"); got != want {
		t.Fatalf("Dir() = %q, want %q", got, want)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/home/example")
	t.Setenv("USERPROFILE", "/home/example")
	if got, want := Dir(), filepath.Join("/home/example", ".config", "f9s", "runbooks"); got != want {
		t.Fatalf("Dir() = %q, want %q", got, want)
	}
}

func TestMatchKindAndGlobSubstring(t *testing.T) {
	books := []Runbook{
		{Name: "skew", Kind: "skew", Body: "x"},
		{Name: "sub", JobGlob: "*orders*", Body: "x"},
	}
	if m := Match(books, "orders-v2", "", "backpressure"); len(m) != 1 || m[0].Name != "sub" {
		t.Fatalf("kind mismatch must be skipped, got %+v", m)
	}
	if m := Match(books, "orders-v2", "", ""); len(m) != 2 {
		t.Fatalf("empty kind matches any runbook kind, got %+v", m)
	}
	if m := Match(books, "billing", "", "skew"); len(m) != 1 || m[0].Name != "skew" {
		t.Fatalf("glob must not match unrelated job, got %+v", m)
	}
}

func TestLoadSkipsNonRunbooks(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignored"), 0o644)
	os.WriteFile(filepath.Join(dir, "empty.md"), []byte("---\njob: x\n---\n"), 0o644)
	os.Mkdir(filepath.Join(dir, "sub.md"), 0o755)
	if got := Load(dir); len(got) != 0 {
		t.Fatalf("want no runbooks, got %+v", got)
	}
	if got := Load(filepath.Join(dir, "missing")); got != nil {
		t.Fatalf("missing dir should yield nil, got %+v", got)
	}
}

func TestInject(t *testing.T) {
	x := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", x)
	if got := Inject("seed", "job", ""); got != "seed" {
		t.Fatalf("no runbooks must return the seed unchanged, got %q", got)
	}
	dir := Dir()
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "all.md"), []byte("Check checkpoints."), 0o644)
	got := Inject("seed", "job", "")
	if !strings.HasPrefix(got, `TEAM RUNBOOK "all"`) || !strings.Contains(got, "Check checkpoints.") || !strings.HasSuffix(got, "seed") {
		t.Fatalf("runbook must be prepended to the seed, got %q", got)
	}
}
