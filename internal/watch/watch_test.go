package watch

import (
	"testing"
	"time"
)

func TestCooldownAndBudget(t *testing.T) {
	s := NewStore()
	now := time.Now()
	if !s.ShouldInvestigate("j1|skew", now) {
		t.Fatal("first investigation must be allowed")
	}
	if s.ShouldInvestigate("j1|skew", now.Add(time.Minute)) {
		t.Fatal("same fingerprint within 30m must be blocked")
	}
	if !s.ShouldInvestigate("j1|backpressure", now.Add(time.Minute)) {
		t.Fatal("different kind is a different fingerprint")
	}
	// budget: 4/hour total (2 used)
	if !s.ShouldInvestigate("j2|skew", now.Add(2*time.Minute)) || !s.ShouldInvestigate("j3|skew", now.Add(3*time.Minute)) {
		t.Fatal("3rd and 4th within budget must pass")
	}
	if s.ShouldInvestigate("j4|skew", now.Add(4*time.Minute)) {
		t.Fatal("5th within an hour must hit the budget")
	}
	if !s.ShouldInvestigate("j4|skew", now.Add(2*time.Hour)) {
		t.Fatal("budget must free up after an hour")
	}
}

func TestListNewestFirstAndEmpty(t *testing.T) {
	s := NewStore()
	if got := s.List(); got == nil || len(got) != 0 {
		t.Fatalf("empty store must return an empty non-nil slice, got %#v", got)
	}
	s.Add(Result{Job: "a"})
	s.Add(Result{Job: "b"})
	got := s.List()
	if len(got) != 2 || got[0].Job != "b" || got[1].Job != "a" {
		t.Fatalf("want newest first [b a], got %+v", got)
	}
}

func TestAddCapsAtKeepResults(t *testing.T) {
	s := NewStore()
	for i := 0; i < keepResults+5; i++ {
		s.Add(Result{Job: string(rune('a' + i))})
	}
	got := s.List()
	if len(got) != keepResults {
		t.Fatalf("want %d results, got %d", keepResults, len(got))
	}
	if got[0].Job != string(rune('a'+keepResults+4)) {
		t.Fatalf("newest result lost: %q", got[0].Job)
	}
	if got[len(got)-1].Job != string(rune('a'+5)) {
		t.Fatalf("oldest 5 must be evicted, oldest kept is %q", got[len(got)-1].Job)
	}
}

func TestPruneRecentDropsOnlyStaleFingerprints(t *testing.T) {
	s := NewStore()
	now := time.Now()
	s.ShouldInvestigate("old|skew", now.Add(-3*time.Hour))
	s.ShouldInvestigate("new|skew", now.Add(-10*time.Minute))
	s.PruneRecent(now)
	if _, ok := s.recent["old|skew"]; ok {
		t.Fatal("entry older than 2h must be pruned")
	}
	if _, ok := s.recent["new|skew"]; !ok {
		t.Fatal("fresh entry must survive pruning")
	}
	if s.ShouldInvestigate("new|skew", now) {
		t.Fatal("surviving entry must still enforce the cooldown")
	}
}
