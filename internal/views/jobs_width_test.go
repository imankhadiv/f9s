package views

import (
	"strings"
	"testing"

	"github.com/imankhadiv/f9s/internal/config"
	"github.com/imankhadiv/f9s/internal/model"
)

// A populated jobs table (long names, every state) must never emit a line
// wider than the terminal at the widths users actually run.
func TestJobsPopulatedFitsTerminalWidth(t *testing.T) {
	jobs := []model.JobOverview{
		{JID: "a1", Name: "orders-enrichment-streaming-pipeline-with-a-very-long-name-v2", State: "RUNNING", Duration: 93_784_000},
		{JID: "a2", Name: "x", State: "FAILING", Duration: 5},
		{JID: "a3", Name: "nightly-batch-aggregation", State: "RESTARTING", Duration: 3_600_000},
		{JID: "a4", Name: "done", State: "FINISHED"},
		{JID: "a5", Name: "cancelled-job", State: "CANCELED"},
	}
	for _, sz := range [][2]int{{40, 12}, {80, 24}, {100, 30}, {140, 40}} {
		w, h := sz[0], sz[1]
		j := NewJobs(Deps{Cfg: &config.Config{}})
		_, _ = j.Update(jobsMsg{owner: j, gen: 1, jobs: jobs})
		out := j.View(w, h)
		if !strings.Contains(out, "x") {
			t.Fatalf("%dx%d: empty render", w, h)
		}
		for i, line := range strings.Split(out, "\n") {
			if vw := visibleWidth(line); vw > w {
				t.Errorf("%dx%d line %d width %d > %d: %q", w, h, i, vw, w, line)
			}
		}
	}
}
