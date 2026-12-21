package views

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/imankhadiv/f9s/internal/client"
	"github.com/imankhadiv/f9s/internal/config"
	"github.com/imankhadiv/f9s/internal/model"
)

func rescaleHistoryFixture() []model.JobRescale {
	return []model.JobRescale{{
		AttemptID:            7,
		StartTimestampMillis: 1795000000000,
		EndTimestampMillis:   1795000012500,
		TerminalState:        "COMPLETED",
		TerminatedReason:     "SUCCEEDED",
		TriggerCause:         "UPDATE_REQUIREMENT",
		SchedulerStates: []model.SchedulerStateSpan{
			{State: "WAITING_FOR_RESOURCES", DurationMillis: 8000},
			{State: "RESTARTING", DurationMillis: 4500},
		},
		Slots: map[string]model.RescaleSlotChange{
			"default": {Name: "default", PreSlots: 4, PostSlots: 6, DesiredSlots: 6},
		},
		Vertices: map[string]model.RescaleVertexChange{
			"source": {Name: "Kafka source", PreParallelism: 2, PostParallelism: 4, DesiredParallelism: 4, SufficientParallelism: 3},
			"sink":   {Name: "Warehouse sink", PreParallelism: 2, PostParallelism: 2, DesiredParallelism: 2, SufficientParallelism: 2},
		},
	}}
}

func TestRescalesViewShowsCauseAndResourceChanges(t *testing.T) {
	v := NewRescales(Deps{}, "job-1", "orders")
	v.Update(rescalesMsg{
		overview: model.JobRescalesOverview{Counts: model.RescaleCounts{Completed: 5, Failed: 1, Ignored: 2}},
		history:  rescaleHistoryFixture(),
	})

	body := v.View(150, 30)
	for _, want := range []string{
		"completed 5", "failed 1", "ignored 2", "UPDATE REQUIREMENT", "4→6",
		"Kafka source", "2→4", "WAITING FOR RESOURCES", "8s",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rescale view missing %q:\n%s", want, body)
		}
	}
}

func TestRescalesViewExplainsDisabledHistory(t *testing.T) {
	v := NewRescales(Deps{}, "job-1", "orders")
	v.Update(rescalesMsg{overview: model.JobRescalesOverview{}})
	body := v.View(120, 20)
	if !strings.Contains(body, "web.adaptive-scheduler.rescale-history.size") || !strings.Contains(body, "positive integer") {
		t.Fatalf("empty state does not explain how to enable history:\n%s", body)
	}
}

func TestJobDetailGatesRescaleHistoryByCapabilityAndScheduler(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"flink-version":"2.3.0"}`))
	}))
	defer server.Close()
	cl := client.New(config.Context{URL: server.URL})
	if _, err := cl.Overview(); err != nil {
		t.Fatal(err)
	}

	pressHistory := func(t *testing.T, d *JobDetail) tea.Msg {
		t.Helper()
		_, cmd := d.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'H'}})
		if cmd == nil {
			t.Fatal("H must either explain why history is unavailable or open it")
		}
		return cmd()
	}

	t.Run("requires adaptive scheduler", func(t *testing.T) {
		d := NewJobDetail(Deps{CL: cl}, "job-1", "orders")
		d.job.SchedulerType = "Default"
		msg, ok := pressHistory(t, d).(FlashMsg)
		if !ok || !msg.IsErr || !strings.Contains(msg.Text, "AdaptiveScheduler") {
			t.Fatalf("message = %#v", msg)
		}
	})

	t.Run("opens for Flink 2.3 adaptive jobs", func(t *testing.T) {
		d := NewJobDetail(Deps{CL: cl}, "job-1", "orders")
		d.job.SchedulerType = "Adaptive"
		msg, ok := pressHistory(t, d).(PushMsg)
		if !ok {
			t.Fatalf("message = %#v, want PushMsg", msg)
		}
		if _, ok := msg.M.(*Rescales); !ok {
			t.Fatalf("destination = %T, want *Rescales", msg.M)
		}
	})

	t.Run("requires Flink 2.3", func(t *testing.T) {
		old := client.New(config.Context{})
		d := NewJobDetail(Deps{CL: old}, "job-1", "orders")
		d.job.SchedulerType = "Adaptive"
		msg, ok := pressHistory(t, d).(FlashMsg)
		if !ok || !msg.IsErr || !strings.Contains(msg.Text, "Flink 2.3") {
			t.Fatalf("message = %#v", msg)
		}
	})
}
