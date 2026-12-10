package invlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvlogWritesTrail(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	lg := New("prod", "1f13abcd", "my-job", "manual")
	if lg == nil {
		t.Fatal("New returned nil")
	}
	lg.Line("→ get_job(jid=1f13abcd)")
	lg.Close("HYPOTHESIS: the sink is slow.", "")
	files, _ := filepath.Glob(filepath.Join(Dir(), "*.log"))
	if len(files) != 1 {
		t.Fatalf("want 1 log file, got %d", len(files))
	}
	body, _ := os.ReadFile(files[0])
	for _, want := range []string{"my-job", "get_job", "DIAGNOSIS", "the sink is slow"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("log missing %q:\n%s", want, body)
		}
	}
}

func TestDirFallsBackToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	want := filepath.Join(home, ".local", "share", "f9s", "investigations")
	if got := Dir(); got != want {
		t.Fatalf("Dir() = %q, want %q", got, want)
	}
}

func TestNilAndClosedLoggerAreSafe(t *testing.T) {
	var nl *Logger
	nl.Line("ignored")
	nl.Close("answer", "err")

	t.Setenv("XDG_DATA_HOME", t.TempDir())
	lg := New("prod", "abc", "job", "auto")
	lg.Close("", "")
	lg.Line("after close") // must not panic or write
	lg.Close("again", "x") // double close is a no-op
}

func TestCloseRecordsErrorAndShortensJobID(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	lg := New("prod", "0123456789abcdef", "job", "manual")
	lg.Close("", "provider timeout")
	files, _ := filepath.Glob(filepath.Join(Dir(), "*-prod-01234567.log"))
	if len(files) != 1 {
		t.Fatalf("file name should carry the 8-char job id prefix, got %v", files)
	}
	body, _ := os.ReadFile(files[0])
	if !strings.Contains(string(body), "ERROR: provider timeout") {
		t.Errorf("log missing error line:\n%s", body)
	}
	if strings.Contains(string(body), "DIAGNOSIS") {
		t.Errorf("no answer, so no DIAGNOSIS section:\n%s", body)
	}
}
