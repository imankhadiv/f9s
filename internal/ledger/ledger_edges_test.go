package ledger

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDirHonoursXDGDataHome(t *testing.T) {
	x := t.TempDir()
	t.Setenv("XDG_DATA_HOME", x)
	if got, want := Dir(), filepath.Join(x, "f9s", "ledger"); got != want {
		t.Fatalf("Dir() = %q, want %q", got, want)
	}
}

func TestDirFallsBackToHome(t *testing.T) {
	h := t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	if got, want := Dir(), filepath.Join(h, ".local", "share", "f9s", "ledger"); got != want {
		t.Fatalf("Dir() = %q, want %q", got, want)
	}
}

func TestListMissingFileIsEmpty(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	got, err := List("nope")
	if err != nil || len(got) != 0 {
		t.Fatalf("List = %v, %v; want empty, nil", got, err)
	}
}

func TestListSkipsMalformedLinesAndIsNewestFirst(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, p := range []string{"/sp/1", "/sp/2"} {
		if err := Append("ctx", Entry{Time: base.Add(time.Duration(i) * time.Hour), JID: "j", Action: "savepoint", Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.OpenFile(file("ctx"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("not json\n")
	f.Close()
	if err := Append("ctx", Entry{Time: base.Add(2 * time.Hour), JID: "j", Action: "stop", Path: "/sp/3"}); err != nil {
		t.Fatal(err)
	}
	got, err := List("ctx")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Path != "/sp/3" || got[2].Path != "/sp/1" {
		t.Fatalf("want 3 entries newest-first, got %+v", got)
	}
}

func TestContextsAreIsolated(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if err := Append("a", Entry{JID: "j", Path: "/x"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := List("b"); len(got) != 0 {
		t.Fatalf("context b leaked entries: %+v", got)
	}
}

func TestAppendFailsWhenDataDirIsAFile(t *testing.T) {
	x := t.TempDir()
	t.Setenv("XDG_DATA_HOME", x)
	if err := os.WriteFile(filepath.Join(x, "f9s"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Append("c", Entry{JID: "j"}); err == nil {
		t.Fatal("expected error when data dir cannot be created")
	}
}
