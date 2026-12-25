package analyze

import (
	"strings"
	"testing"
)

func TestScrubberAddNameKeepsPlaceholdersStable(t *testing.T) {
	s := NewScrubber([]string{"orders-job"})
	first := s.Scrub("job orders-job on 10.0.0.5")
	s.AddName("billing-job")
	s.AddName("billing-job") // duplicate is a no-op
	s.AddName("")            // empty is a no-op
	if len(s.names) != 2 {
		t.Fatalf("names = %v, want 2 unique entries", s.names)
	}
	second := s.Scrub("job orders-job and billing-job on 10.0.0.5")
	if strings.Contains(second, "billing-job") || strings.Contains(second, "orders-job") {
		t.Fatalf("names leaked: %q", second)
	}
	// The placeholder for the already-known name must not change.
	ph := strings.Fields(first)[1]
	if !strings.Contains(second, ph) {
		t.Fatalf("placeholder %q for orders-job changed: %q -> %q", ph, first, second)
	}
}

func TestScrubberMappingAndRestore(t *testing.T) {
	s := NewScrubber(nil)
	out := s.Scrub("connect to 192.168.1.9:9092")
	if strings.Contains(out, "192.168.1.9") {
		t.Fatalf("ip leaked: %q", out)
	}
	m := s.Mapping()
	if len(m) != 1 {
		t.Fatalf("mapping = %v, want 1 entry", m)
	}
	if got := s.Restore(out); got != "connect to 192.168.1.9:9092" {
		t.Fatalf("restore = %q", got)
	}
}

func TestFirstLinesAndFirstLine(t *testing.T) {
	if got := firstLines("a\nb\nc", 5); got != "a\nb\nc" {
		t.Fatalf("short input changed: %q", got)
	}
	got := firstLines("a\nb\nc\nd", 2)
	if got != "a\nb\n  …(truncated)" {
		t.Fatalf("truncated = %q", got)
	}
	if firstLine("one\ntwo") != "one" || firstLine("solo") != "solo" {
		t.Fatal("firstLine mismatch")
	}
}

func TestOrUnknownAndMaxF(t *testing.T) {
	if orUnknown("") != "unknown" || orUnknown("x") != "x" {
		t.Fatal("orUnknown mismatch")
	}
	if maxF(nil) != 0 || maxF([]float64{1, 7.5, 3}) != 7.5 {
		t.Fatal("maxF mismatch")
	}
	if maxF([]float64{-2, -1}) != 0 {
		t.Fatal("maxF floors at zero")
	}
}

func TestCkptMetricStringAndNext(t *testing.T) {
	want := []string{"state size", "duration", "uploaded", "alignment buffered"}
	m := CkptStateSize
	for i, w := range want {
		if m.String() != w {
			t.Fatalf("metric %d = %q, want %q", i, m.String(), w)
		}
		m = m.Next()
	}
	if m != CkptStateSize {
		t.Fatalf("Next did not wrap, got %v", m)
	}
}
