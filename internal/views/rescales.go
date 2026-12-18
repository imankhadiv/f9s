package views

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/imankhadiv/f9s/internal/model"
	"github.com/imankhadiv/f9s/internal/ui/styles"
	"github.com/imankhadiv/f9s/internal/uitable"
)

type rescalesMsg struct {
	overview model.JobRescalesOverview
	history  []model.JobRescale
	err      error
}

// Rescales shows Flink 2.3 AdaptiveScheduler rescale history for one job.
type Rescales struct {
	deps     Deps
	jid      string
	name     string
	overview model.JobRescalesOverview
	history  []model.JobRescale
	tbl      *uitable.Model
	err      string
}

// NewRescales builds the rescale-history view for one adaptive job.
func NewRescales(deps Deps, jid, name string) *Rescales {
	tbl := newTable([]uitable.Column{
		{Title: "TRY", Width: 5, Right: true},
		{Title: "STATUS", Width: 10},
		{Title: "AGE", Width: 8, Right: true},
		{Title: "DURATION", Width: 9, Right: true},
		{Title: "TRIGGER", Width: -1},
		{Title: "RESULT", Width: 18},
		{Title: "SLOTS", Width: 9, Right: true},
		{Title: "VERTICES", Width: 8, Right: true},
	})
	return &Rescales{deps: deps, jid: jid, name: name, tbl: tbl}
}

func (r *Rescales) Title() string   { return "rescale history" }
func (r *Rescales) Filtering() bool { return false }
func (r *Rescales) Bindings() []key.Binding {
	return []key.Binding{binding("esc", "esc", "back")}
}

func (r *Rescales) Init() tea.Cmd { return r.Refresh() }

func (r *Rescales) Refresh() tea.Cmd {
	cl, jid := r.deps.CL, r.jid
	return func() tea.Msg {
		overview, err := cl.JobRescalesOverview(jid)
		if err != nil {
			return rescalesMsg{err: err}
		}
		history, err := cl.JobRescaleHistory(jid)
		return rescalesMsg{overview: overview, history: history, err: err}
	}
}

func (r *Rescales) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case rescalesMsg:
		if msg.err != nil {
			r.err = msg.err.Error()
			return r, nil
		}
		r.err = ""
		r.overview, r.history = msg.overview, msg.history
		rows := make([][]uitable.Cell, 0, len(r.history))
		for _, event := range r.history {
			stateStyle := styles.StateStyle(event.TerminalState)
			if event.TerminalState == "IGNORED" {
				stateStyle = styles.Dim()
			}
			rows = append(rows, []uitable.Cell{
				uitable.Plain(fmt.Sprintf("#%d", event.AttemptID)),
				uitable.Styled(event.TerminalState, stateStyle),
				uitable.Plain(model.FmtAge(event.StartTimestampMillis)),
				uitable.Plain(model.FmtDuration(rescaleDuration(event))),
				uitable.Plain(humanRescaleEnum(event.TriggerCause)),
				uitable.Plain(humanRescaleEnum(event.TerminatedReason)),
				uitable.Styled(rescaleSlots(event), styles.StateText()),
				uitable.Plain(rescaleVertices(event)),
			})
		}
		r.tbl.SetRows(rows)
	case tea.KeyMsg:
		r.tbl.Update(msg)
	}
	return r, nil
}

func rescaleDuration(event model.JobRescale) int64 {
	if event.EndTimestampMillis > event.StartTimestampMillis {
		return event.EndTimestampMillis - event.StartTimestampMillis
	}
	var total int64
	for _, state := range event.SchedulerStates {
		total += state.DurationMillis
	}
	return total
}

func humanRescaleEnum(value string) string {
	return strings.ReplaceAll(value, "_", " ")
}

func rescaleSlots(event model.JobRescale) string {
	if len(event.Slots) == 0 {
		return "-"
	}
	var before, after int
	for _, slots := range event.Slots {
		before += slots.PreSlots
		after += slots.PostSlots
	}
	return fmt.Sprintf("%d→%d", before, after)
}

func rescaleVertices(event model.JobRescale) string {
	if len(event.Vertices) == 0 {
		return "-"
	}
	changed := 0
	for _, vertex := range event.Vertices {
		if vertex.PreParallelism != vertex.PostParallelism {
			changed++
		}
	}
	return fmt.Sprintf("%d/%d", changed, len(event.Vertices))
}

func (r *Rescales) selectedDetail() string {
	if len(r.history) == 0 {
		return ""
	}
	i := r.tbl.Cursor()
	if i < 0 || i >= len(r.history) {
		i = 0
	}
	event := r.history[i]
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s · %s %s · %s %s\n",
		styles.Dim().Render("why"), humanRescaleEnum(event.TriggerCause),
		styles.Dim().Render("result"), humanRescaleEnum(event.TerminatedReason),
		styles.Dim().Render("slots"), rescaleSlots(event))

	vertexNames := make([]string, 0, len(event.Vertices))
	for name := range event.Vertices {
		vertexNames = append(vertexNames, name)
	}
	sort.Strings(vertexNames)
	for _, name := range vertexNames {
		vertex := event.Vertices[name]
		if vertex.PreParallelism == vertex.PostParallelism {
			continue
		}
		fmt.Fprintf(&b, "  %s %d→%d", vertex.Name, vertex.PreParallelism, vertex.PostParallelism)
		if vertex.DesiredParallelism > 0 {
			fmt.Fprintf(&b, " · wanted %d", vertex.DesiredParallelism)
		}
		if vertex.SufficientParallelism > 0 {
			fmt.Fprintf(&b, " · sufficient %d", vertex.SufficientParallelism)
		}
		b.WriteByte('\n')
	}

	if len(event.SchedulerStates) > 0 {
		b.WriteString("  ")
		for i, state := range event.SchedulerStates {
			if i > 0 {
				b.WriteString(" → ")
			}
			fmt.Fprintf(&b, "%s %s", humanRescaleEnum(state.State), model.FmtDuration(state.DurationMillis))
		}
		b.WriteByte('\n')
	}
	for _, state := range event.SchedulerStates {
		if state.Exception != "" {
			fmt.Fprintf(&b, "%s %s: %s\n", styles.ErrText().Render("⚠"), humanRescaleEnum(state.State), truncate(state.Exception, 110))
			break
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// AIContext grounds the side panel in the selected rescale event.
func (r *Rescales) AIContext() (string, []string) {
	var b strings.Builder
	fmt.Fprintf(&b, "## On screen: rescale history for %s\n", r.name)
	c := r.overview.Counts
	fmt.Fprintf(&b, "counts: %d completed · %d failed · %d ignored · %d in progress\n",
		c.Completed, c.Failed, c.Ignored, c.InProgress)
	if len(r.history) > 0 {
		event := r.history[r.tbl.Cursor()]
		fmt.Fprintf(&b, "selected: attempt %d · %s · trigger %s · result %s · slots %s · vertices changed %s\n",
			event.AttemptID, event.TerminalState, event.TriggerCause, event.TerminatedReason,
			rescaleSlots(event), rescaleVertices(event))
	}
	return b.String(), []string{r.name}
}

func (r *Rescales) View(width, height int) string {
	c := r.overview.Counts
	right := fmt.Sprintf("completed %d · failed %d · ignored %d · active %d", c.Completed, c.Failed, c.Ignored, c.InProgress)
	return framed(width, height, "Rescales", len(r.history), right, func(iw, ih int) string {
		if r.err != "" {
			return errorBanner(r.err)
		}
		if len(r.history) == 0 {
			return centered(iw, ih, emptyState("No rescale history recorded.\nSet web.adaptive-scheduler.rescale-history.size to a positive integer."))
		}
		detail := r.selectedDetail()
		detailHeight := strings.Count(detail, "\n") + 1
		tableHeight := ih - detailHeight - 1
		if tableHeight < 4 {
			tableHeight = 4
		}
		r.tbl.SetSize(iw, tableHeight)
		return r.tbl.View() + "\n" + detail
	})
}
