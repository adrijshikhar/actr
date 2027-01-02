package tui

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/stretchr/testify/assert"

	"github.com/adrijshikhar/actr/internal/monitor"
)

// textColors are all colours in colors.go except the one for lines and borders.
var textColors = []lipgloss.AdaptiveColor{
	colorText, colorInput, colorMuted, colorDim, colorFaint, colorAccent, colorGreen, colorRunning,
	colorRed, colorNoMatch, colorYellow, colorPurple, colorViolet, colorCyan,
}

// useTerminal sets the global lipgloss state, so its callers must not run in parallel.
func useTerminal(t *testing.T, dark bool) {
	t.Helper()
	oldDark, oldProfile := lipgloss.HasDarkBackground(), lipgloss.ColorProfile()
	t.Cleanup(func() {
		lipgloss.SetHasDarkBackground(oldDark)
		lipgloss.SetColorProfile(oldProfile)
	})
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(dark)
}

var (
	sgrPattern = regexp.MustCompile("\x1b\\[([0-9;]*)m")
	fgPattern  = regexp.MustCompile(`38;2;\d+;\d+;\d+`)
)

// fgOf is the sequence lipgloss writes for a foreground colour; termenv rounds some channels down.
func fgOf(hex string) string {
	return fgPattern.FindString(lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render("x"))
}

func contrastOnWhite(t *testing.T, hex string) float64 {
	t.Helper()
	lum := 0.0
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		v, err := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		assert.NoError(t, err)
		c := float64(v) / 255
		if c <= 0.04045 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		lum += weight * c
	}
	return 1.05 / (lum + 0.05)
}

func TestColors_LightTextContrast(t *testing.T) {
	for _, c := range textColors {
		assert.GreaterOrEqual(t, contrastOnWhite(t, c.Light), 4.5, "light value of %s", c.Dark)
	}
}

func TestColors_LightDashboardHasNoDarkText(t *testing.T) {
	useTerminal(t, false)
	allowed := map[string]bool{fgOf(colorBorder.Light): true}
	for _, c := range textColors {
		allowed[fgOf(c.Light)] = true
	}

	m := NewDashboardModel(testSocketPath(t))
	m.ready = true
	var views strings.Builder
	press := func(msgs ...tea.Msg) {
		for _, msg := range msgs {
			m.Update(msg)
			views.WriteString(m.View())
		}
	}
	key := func(s string) tea.Msg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

	press(tea.WindowSizeMsg{Width: 120, Height: 40}) // standby
	m.SetOffline(true)
	press(tea.WindowSizeMsg{Width: 120, Height: 40})
	m.SetOffline(false)

	var steps []*monitor.StepInfo
	for i, status := range []monitor.StepStatus{
		monitor.StatusRunning, monitor.StatusSuccess, monitor.StatusFailed,
		monitor.StatusSkipped, monitor.StatusInterrupted, monitor.StatusQueued,
	} {
		id := "step-" + strconv.Itoa(i)
		steps = append(steps, &monitor.StepInfo{ID: id, Name: id, Status: status})
	}
	m.ApplySnapshot(&monitor.Snapshot{RunnerName: "r", ActiveJobs: []*monitor.JobInfo{{
		ID: "job-1", Name: "Build", Workflow: "ci.yml", Repo: "o/r", Status: monitor.StatusRunning, Steps: steps,
	}}})
	press(tea.WindowSizeMsg{Width: 120, Height: 40}) // root state with an active job
	m.stepLogs["job-1/step-0"] = []string{"alpha", "beta"}
	m.Tree().SelectRow(4)
	_ = m.updateActiveStepLogs()
	press(
		tea.KeyMsg{Type: tea.KeyTab}, key("j"), key("f"), key("f"),
		key("/"), key("z"), tea.KeyMsg{Type: tea.KeyEsc},
		tea.KeyMsg{Type: tea.KeyTab}, key("/"), key("step"), tea.KeyMsg{Type: tea.KeyEnter},
		tea.KeyMsg{Type: tea.KeyEsc}, key("e"), tea.WindowSizeMsg{Width: 160, Height: 60},
	)
	m.setToast("done")
	views.WriteString(m.View())
	views.WriteString(RenderBrailleAreaGraph([]float64{1, 5, 9}, 10, 2, 10, colorPurple))

	checked := 0
	for _, sgr := range sgrPattern.FindAllStringSubmatch(views.String(), -1) {
		fg := fgPattern.FindString(sgr[1])
		if fg == "" || strings.Contains(sgr[1], "48;") {
			continue
		}
		checked++
		if !allowed[fg] {
			assert.Failf(t, "dark text colour on a light terminal", "%s", fg)
			allowed[fg] = true // report each colour once
		}
	}
	assert.Positive(t, checked)
}

func TestColors_SelectedStatusGlyph(t *testing.T) {
	root := &TreeNode{ID: "root", Label: "root", Status: monitor.StatusSuccess, NodeType: NodeStep}
	for dark, want := range map[bool]string{true: colorGreen.Dark, false: "#FFFFFF"} {
		useTerminal(t, dark)
		line := NewTreeWidget(root).View(30)
		var glyphSGR string
		for _, part := range strings.SplitAfter(line, "✓") {
			if strings.HasSuffix(part, "✓") {
				all := sgrPattern.FindAllStringSubmatch(part, -1)
				glyphSGR = all[len(all)-1][1]
				break
			}
		}
		assert.Contains(t, glyphSGR, fgOf(want), "dark=%v", dark)
		assert.Contains(t, glyphSGR, "48;2;", "dark=%v", dark)
	}
}

func TestColors_GradientFollowsBackground(t *testing.T) {
	useTerminal(t, false)
	assert.Equal(t, "#0369A1", gradientStop(colorAccent))
	lipgloss.SetHasDarkBackground(true)
	assert.Equal(t, "#38BDF8", gradientStop(colorAccent))
}
