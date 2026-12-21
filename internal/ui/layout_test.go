package ui

import (
	"strings"
	"testing"

	"github.com/imankhadiv/f9s/internal/config"
	"github.com/imankhadiv/f9s/internal/sentinel"
	"github.com/imankhadiv/f9s/internal/ui/styles"
	"github.com/imankhadiv/f9s/internal/views"
)

// panelTestView fills the space it is given, like every framed view does.
type panelTestView struct{ helpTestView }

func (*panelTestView) View(w, h int) string {
	return styles.TitledPanel("test", 1, "", "body", w, h)
}

// A screen taller than the terminal loses its top lines, so the chrome and
// the view must add up to exactly the terminal height in every mode.
func TestScreenIsExactlyTerminalHeight(t *testing.T) {
	for _, h := range []int{10, 16, 24, 30, 50} {
		for _, w := range []int{60, 100, 160} {
			for _, mode := range []string{"normal", "flash", "drilled", "command", "command-no-match"} {
				a := &App{
					width: w, height: h,
					cmdInput:    newCmdInput(),
					stack:       []views.Model{&panelTestView{}},
					cfg:         &config.Config{Contexts: map[string]config.Context{"test": {URL: "http://unused"}}},
					contextName: "test",
					everSeen:    true,
					sent:        sentinel.NewPersistent("test"),
				}
				switch mode {
				case "flash":
					a.flash = "saved"
				case "drilled":
					a.stack = append(a.stack, &panelTestView{})
				case "command", "command-no-match":
					a.cmdMode = true
					if mode == "command-no-match" {
						a.cmdInput.SetValue("zzzz")
					}
					a.cmdSug.update(a.cmdInput.Value())
				}
				if got := len(strings.Split(a.View(), "\n")); got != h {
					t.Errorf("%s at %dx%d: %d lines, want %d", mode, w, h, got, h)
				}
			}
		}
	}
}
