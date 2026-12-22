package views

import (
	"testing"
	"time"

	"github.com/imankhadiv/f9s/internal/config"
	"github.com/imankhadiv/f9s/internal/model"
	"github.com/imankhadiv/f9s/internal/sentinel"
)

// Triage puts problems first, and a running job with an open alert is a
// problem: it must sort above healthy running jobs, below crash-looping ones.
func TestTriageSortsAlertingRunningJobsAboveHealthyOnes(t *testing.T) {
	sent := sentinel.New()
	now := time.Now()
	for i := 0; i < 10; i++ { // enough bad samples to open the alert
		sent.ObserveCondition(sentinel.Key{JID: "z1", VID: "v"}, "skew", "zeta-skewed", "v", true, now.Add(time.Duration(i)*time.Second))
	}
	if len(sent.OpenAlerts()) == 0 {
		t.Fatal("test setup: alert did not open")
	}
	cfg := &config.Config{RefreshRate: 2, Contexts: map[string]config.Context{"dev": {}}}
	j := NewJobs(Deps{Ctx: "dev", Cfg: cfg, Sentinel: sent})
	j.all = []model.JobOverview{
		{JID: "a1", Name: "alpha-healthy", State: "RUNNING"},
		{JID: "z1", Name: "zeta-skewed", State: "RUNNING"},
		{JID: "r1", Name: "restarting", State: "RESTARTING"},
	}
	j.applyFilter()
	var got []string
	for _, job := range j.filtered {
		got = append(got, job.Name)
	}
	want := []string{"restarting", "zeta-skewed", "alpha-healthy"}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("triage order = %v, want %v", got, want)
		}
	}
}
