package pins

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPinsRoundTrip(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if got := Load("ctx"); len(got) != 0 {
		t.Fatalf("empty context should load no pins, got %d", len(got))
	}
	want := []Pin{{Display: "heap", Path: "/tm", Keys: []string{"Status.JVM.Memory.Heap.Used"}}}
	Save("ctx", want)
	got := Load("ctx")
	if len(got) != 1 || got[0].Display != "heap" || got[0].Keys[0] != "Status.JVM.Memory.Heap.Used" {
		t.Fatalf("round-trip lost data: %+v", got)
	}
}

func TestLoadOrDefault(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if got := LoadOrDefault("fresh"); len(got) != len(Defaults()) || len(got) == 0 {
		t.Fatalf("a fresh context gets the curated pins, got %d", len(got))
	}
	Save("cleared", []Pin{})
	if got := LoadOrDefault("cleared"); len(got) != 0 {
		t.Fatalf("an explicitly emptied pin set must stay empty, got %d", len(got))
	}
	seen := map[string]bool{}
	for _, p := range Defaults() {
		if seen[SeriesID(p)] || seen[p.Display] {
			t.Fatalf("duplicate default pin %q", p.Display)
		}
		seen[SeriesID(p)], seen[p.Display] = true, true
	}
}

func TestLoadCorruptFileIsEmpty(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	Save("ctx", []Pin{{Display: "x", Path: "/p", Keys: []string{"k"}}})
	if err := os.WriteFile(file("ctx"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Load("ctx"); got != nil {
		t.Fatalf("corrupt pin file must load as empty, got %+v", got)
	}
}

func TestFileFallsBackToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	want := filepath.Join(home, ".local", "share", "f9s", "pins", "ctx.json")
	if got := file("ctx"); got != want {
		t.Fatalf("file() = %q, want %q", got, want)
	}
}

func TestSeriesID(t *testing.T) {
	a := Pin{Path: "/jobmanager/metrics", Keys: []string{"a", "b"}}
	if got := SeriesID(a); got != "/jobmanager/metrics|a,b" {
		t.Fatalf("SeriesID = %q", got)
	}
	b := Pin{Path: "/jobmanager/metrics", Keys: []string{"a"}}
	if SeriesID(a) == SeriesID(b) {
		t.Fatal("pins with different keys must have different series IDs")
	}
}
