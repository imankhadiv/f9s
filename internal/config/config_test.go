package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CurrentContext != "local" || cfg.RefreshRate != 2 {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
	if _, ok := cfg.Contexts["local"]; !ok {
		t.Error("default local context missing")
	}
}

func TestLoadResolveSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	yaml := `currentContext: prod
refreshRate: 5
contexts:
  prod:
    url: https://flink.prod:8081
    kubeContext: prod-us
    readOnly: true
    stateVolumeGB: 500
    auth:
      type: bearer
      tokenEnv: FLINK_TOKEN
  staging:
    url: http://flink.staging:8081
`
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RefreshRate != 5 || cfg.CurrentContext != "prod" {
		t.Fatalf("scalars not parsed: %+v", cfg)
	}

	// Resolve: current, named, missing.
	name, ctx, err := cfg.Resolve("")
	if err != nil || name != "prod" || !ctx.ReadOnly || ctx.StateVolumeGB != 500 || ctx.KubeContext != "prod-us" {
		t.Fatalf("Resolve(current) wrong: %q %+v %v", name, ctx, err)
	}
	if _, c, err := cfg.Resolve("staging"); err != nil || c.URL != "http://flink.staging:8081" {
		t.Fatalf("Resolve(staging) wrong: %+v %v", c, err)
	}
	if _, _, err := cfg.Resolve("ghost"); err == nil {
		t.Error("Resolve of unknown context should error")
	}

	// Auth resolution: env var beats literal.
	t.Setenv("FLINK_TOKEN", "s3cr3t")
	if tok := ctx.Auth.BearerToken(); tok != "s3cr3t" {
		t.Errorf("BearerToken from env = %q", tok)
	}

	// Save round-trip preserves the parsed config.
	cfg.Path = filepath.Join(t.TempDir(), "out.yaml")
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(cfg.Path)
	if err != nil {
		t.Fatal(err)
	}
	// Unix file modes only — Windows reports 0666 regardless of the mode
	// passed to os.WriteFile.
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("saved config should be 0600, got %v", fi.Mode().Perm())
	}
	reloaded, err := Load(cfg.Path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CurrentContext != "prod" || !reloaded.Contexts["prod"].ReadOnly || reloaded.Contexts["prod"].KubeContext != "prod-us" {
		t.Fatalf("round-trip lost data: %+v", reloaded)
	}
}

func TestAnonymizeOnDefaultsToTrue(t *testing.T) {
	f, tr := false, true
	for _, tc := range []struct {
		name string
		a    AI
		want bool
	}{
		{"unset", AI{}, true},
		{"explicit true", AI{Anonymize: &tr}, true},
		{"explicit false", AI{Anonymize: &f}, false},
	} {
		if got := tc.a.AnonymizeOn(); got != tc.want {
			t.Errorf("%s: AnonymizeOn() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDefaultPathHonoursXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if got, want := DefaultPath(), filepath.Join("/xdg", "f9s", "config.yaml"); got != want {
		t.Fatalf("DefaultPath() = %q, want %q", got, want)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "/home/example")
	t.Setenv("USERPROFILE", "/home/example")
	if got, want := DefaultPath(), filepath.Join("/home/example", ".config", "f9s", "config.yaml"); got != want {
		t.Fatalf("DefaultPath() = %q, want %q", got, want)
	}
}

func TestLoadNormalisesEdgeCases(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// Non-positive refresh rate and unknown current context fall back.
	cfg, err := Load(write("a.yaml", "currentContext: ghost\nrefreshRate: -3\ncontexts:\n  only:\n    url: http://flink:8081\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RefreshRate != 2 {
		t.Errorf("refreshRate = %d, want 2", cfg.RefreshRate)
	}
	if _, ok := cfg.Contexts[cfg.CurrentContext]; !ok {
		t.Errorf("currentContext %q must name a configured context", cfg.CurrentContext)
	}

	// An empty file yields the default local context.
	cfg, err = Load(write("b.yaml", ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Contexts["local"]; !ok || cfg.RefreshRate != 2 {
		t.Errorf("empty file should keep defaults: %+v", cfg)
	}

	// Malformed YAML names the file in the error.
	bad := write("c.yaml", "contexts: [unclosed")
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("want parse error naming %s, got %v", bad, err)
	}

	// A directory in place of the file is a read error, not "missing".
	if _, err := Load(dir); err == nil {
		t.Error("Load of a directory should error")
	}
}

func TestBearerToken(t *testing.T) {
	t.Setenv("F9S_TEST_TOKEN", "from-env")
	if got := (Auth{Token: "literal", TokenEnv: "F9S_TEST_TOKEN"}).BearerToken(); got != "from-env" {
		t.Errorf("tokenEnv should win, got %q", got)
	}
	if got := (Auth{Token: "literal"}).BearerToken(); got != "literal" {
		t.Errorf("literal token = %q", got)
	}
	if got := (Auth{TokenEnv: "F9S_TEST_UNSET_VAR"}).BearerToken(); got != "" {
		t.Errorf("unset env should be empty, got %q", got)
	}
}

func TestSaveDefaultPathAndPerms(t *testing.T) {
	x := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", x)
	cfg := &Config{CurrentContext: "a", RefreshRate: 3, Contexts: map[string]Context{"a": {URL: "http://flink:8081"}}}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(x, "f9s", "config.yaml")
	st, err := os.Stat(p)
	if err != nil {
		t.Fatalf("Save with empty Path should write to DefaultPath: %v", err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", st.Mode().Perm())
	}
	got, err := Load(p)
	if err != nil || got.RefreshRate != 3 || got.Contexts["a"].URL != "http://flink:8081" {
		t.Errorf("round trip failed: %+v %v", got, err)
	}

	// Unwritable parent: a file where the directory should be.
	blocker := filepath.Join(x, "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Path = filepath.Join(blocker, "sub", "config.yaml")
	if err := Save(cfg); err == nil {
		t.Error("Save under a regular file should error")
	}
}

// An unknown currentContext must fall back to the same context every time,
// not to whichever key Go's map iteration happens to yield first.
func TestLoadUnknownCurrentContextIsDeterministic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	yaml := `currentContext: missing
contexts:
  zeta: {url: "http://z:8081"}
  alpha: {url: "http://a:8081"}
  mid: {url: "http://m:8081"}
`
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		cfg, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.CurrentContext != "alpha" {
			t.Fatalf("run %d: CurrentContext = %q, want %q", i, cfg.CurrentContext, "alpha")
		}
	}
}
