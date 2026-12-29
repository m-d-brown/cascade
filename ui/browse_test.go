package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/m-d-brown/cascade/history"
)

// flowLine renders one flow.log line: timestamp, level, call path, message.
func flowLine(path, msg string) string {
	return fmt.Sprintf("12:00:00.000 INFO  %-24s %s\n", path, msg)
}

// writeFlow writes a flow.log built from (callPath, message) pairs.
func writeFlow(t *testing.T, file string, entries ...[2]string) {
	t.Helper()
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(flowLine(e[0], e[1]))
	}
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// flowLog writes a fresh flow.log and returns its path.
func flowLog(t *testing.T, entries ...[2]string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "flow.log")
	writeFlow(t, f, entries...)
	return f
}

// browseModel is a finished, keep-up run of three calls, ready to step through.
func browseModel(t *testing.T) *model {
	t.Helper()
	m := newModel(func() {})
	m.keepUp = true
	m.width, m.height = 80, 24
	now := time.Now()
	lf := flowLog(t,
		[2]string{"release/build", "compiling"},
		[2]string{"release/build", "linking"},
		[2]string{"release/build", "built ok"},
		[2]string{"release/publish", "uploading"},
		[2]string{"release/publish", "uploaded"},
	)
	m.apply(history.Event{Kind: history.RunStarted, Time: now, LogPath: lf})
	m.apply(history.Event{Kind: history.TaskStarted, Path: "release", Status: history.Running, Time: now})
	m.apply(history.Event{Kind: history.TaskStarted, Path: "release/build", Parent: "release", Status: history.Running, Time: now})
	m.apply(history.Event{Kind: history.TaskStarted, Path: "release/publish", Parent: "release", Status: history.Running, Time: now})
	for _, p := range []string{"release/build", "release/publish", "release"} {
		m.apply(history.Event{Kind: history.TaskFinished, Path: p, Status: history.Succeeded,
			Result: &history.TaskResult{Status: history.Succeeded, Summary: "ok", Duration: time.Second}})
	}
	m.apply(history.Event{Kind: history.RunFinished, Outcome: &history.Result{}})
	return m
}

func send(m *model, msg tea.Msg) *model {
	next, _ := m.Update(msg)
	return next.(*model)
}

func TestRunFinishedWithKeepUpBrowsesInsteadOfQuitting(t *testing.T) {
	m := newModel(func() {})
	m.keepUp = true
	m.apply(history.Event{Kind: history.TaskStarted, Path: "a", Status: history.Running})
	cmd := m.apply(history.Event{Kind: history.RunFinished, Outcome: &history.Result{}})
	if cmd != nil {
		t.Fatal("a keep-up run should not quit on RunFinished")
	}
	if m.cursor != "a" {
		t.Fatalf("cursor=%q, want the first row", m.cursor)
	}
	out := m.View()
	if !strings.Contains(out, "▸") || !strings.Contains(out, "q quit") {
		t.Fatalf("finished keep-up view missing cursor or quit hint:\n%s", out)
	}
}

func TestCursorStartsOnFirstRowByDefaultWhileRunning(t *testing.T) {
	m := newModel(func() {})
	m.width, m.height = 80, 24
	m.apply(history.Event{Kind: history.RunStarted, Time: time.Now()})
	m.apply(history.Event{Kind: history.TaskStarted, Path: "release", Status: history.Running, Time: time.Now()})
	m.apply(history.Event{Kind: history.TaskStarted, Path: "release/build", Parent: "release", Status: history.Running, Time: time.Now()})

	if m.cursor != "release" {
		t.Fatalf("cursor = %q, want release on first started task", m.cursor)
	}
	out := m.View()
	if !strings.Contains(out, "▸") {
		t.Fatalf("running view missing default cursor:\n%s", out)
	}
	if !strings.Contains(out, "ctrl+c abort") {
		t.Fatalf("running view missing ctrl+c abort hint:\n%s", out)
	}
	if strings.Contains(out, "q abort") || strings.Contains(out, "press q") {
		t.Fatalf("running view should not advertise q as an abort key:\n%s", out)
	}
}

func TestQAndEscDoNotAbortActiveRun(t *testing.T) {
	canceled := false
	m := newModel(func() { canceled = true })
	m.width, m.height = 80, 24
	m.apply(history.Event{Kind: history.TaskStarted, Path: "a", Status: history.Running})

	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	send(m, tea.KeyMsg{Type: tea.KeyEsc})
	if canceled || m.aborting {
		t.Fatalf("q or esc aborted active run: canceled=%v aborting=%v", canceled, m.aborting)
	}

	send(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if !canceled || !m.aborting {
		t.Fatalf("ctrl+c did not abort active run: canceled=%v aborting=%v", canceled, m.aborting)
	}
}

func TestQAndEscInLogPaneClosePaneWithoutAbortingActiveRun(t *testing.T) {
	canceled := false
	m := browseModel(t)
	m.cancel = func() { canceled = true }
	m.finished = false

	send(m, tea.KeyMsg{Type: tea.KeyDown})
	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.logView == nil {
		t.Fatal("log pane did not open")
	}

	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if m.logView != nil {
		t.Fatal("q did not close the log pane")
	}
	if canceled || m.aborting {
		t.Fatalf("q in log pane aborted active run: canceled=%v aborting=%v", canceled, m.aborting)
	}

	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	send(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.logView != nil || canceled || m.aborting {
		t.Fatalf("esc in log pane should return to tree without aborting: logView=%v canceled=%v", m.logView, canceled)
	}

	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	send(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if !canceled || !m.aborting {
		t.Fatalf("ctrl+c in log pane did not abort active run: canceled=%v aborting=%v", canceled, m.aborting)
	}
}

func TestQInLogPaneReturnsToTreeWhenFinished(t *testing.T) {
	m := browseModel(t)
	send(m, tea.KeyMsg{Type: tea.KeyDown})
	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.logView == nil {
		t.Fatal("log pane did not open")
	}

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	m = next.(*model)
	if m.logView != nil || cmd != nil {
		t.Fatalf("q in log pane should return to tree without quitting: logView=%v cmd=%v", m.logView, cmd)
	}

	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("q in finished tree should quit")
	}
}

func TestBrowseCursorStepsThroughRowsAndClampsAtTheEnds(t *testing.T) {
	m := browseModel(t)
	if got := m.cursor; got != "release" {
		t.Fatalf("cursor = %q, want the first row", got)
	}
	send(m, tea.KeyMsg{Type: tea.KeyDown})
	send(m, tea.KeyMsg{Type: tea.KeyDown})
	if got := m.cursor; got != "release/publish" {
		t.Fatalf("cursor = %q, want release/publish after two downs", got)
	}
	send(m, tea.KeyMsg{Type: tea.KeyDown}) // past the end
	if got := m.cursor; got != "release/publish" {
		t.Fatalf("cursor = %q, want it clamped at the last row", got)
	}
	for i := 0; i < 5; i++ {
		send(m, tea.KeyMsg{Type: tea.KeyUp})
	}
	if got := m.cursor; got != "release" {
		t.Fatalf("cursor = %q, want it clamped at the first row", got)
	}
}

func TestEnterOpensTheSelectedStepsLog(t *testing.T) {
	m := browseModel(t)
	send(m, tea.KeyMsg{Type: tea.KeyDown}) // release/build
	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.logView == nil || m.logView.path != "release/build" {
		t.Fatalf("logView = %+v, want release/build's log", m.logView)
	}
	// Only release/build's lines, not release/publish's.
	if len(m.logView.lines) != 3 {
		t.Fatalf("logView lines = %v, want the 3 tagged release/build", m.logView.lines)
	}
	out := m.View()
	for _, want := range []string{"build", "compiling", "linking", "built ok"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log view missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "uploading") {
		t.Fatalf("log view leaked another call's lines:\n%s", out)
	}
}

func TestEnterAtTheEndOfALogMovesToTheNextStep(t *testing.T) {
	m := browseModel(t)
	send(m, tea.KeyMsg{Type: tea.KeyDown})  // release/build
	send(m, tea.KeyMsg{Type: tea.KeyEnter}) // open its log, short, so already at the end
	if !m.logView.vp.AtBottom() {
		t.Fatalf("YOffset = %d, want the whole short log already at bottom", m.logView.vp.YOffset)
	}
	send(m, tea.KeyMsg{Type: tea.KeyEnter}) // at the end: roll on to the next step
	if m.logView == nil || m.logView.path != "release/publish" {
		t.Fatalf("logView = %+v, want it advanced to release/publish", m.logView)
	}
	if m.cursor != "release/publish" {
		t.Fatalf("cursor = %q, want it to follow the log to release/publish", m.cursor)
	}
	if !strings.Contains(m.View(), "uploaded") {
		t.Fatalf("expected the next step's log on screen:\n%s", m.View())
	}
}

func TestEnterPagesDownALongLogBeforeAdvancing(t *testing.T) {
	m := browseModel(t)
	m.height = 8 // body of 4 lines
	entries := make([][2]string, 0, 30)
	for i := 0; i < 30; i++ {
		entries = append(entries, [2]string{"release/build", "line"})
	}
	writeFlow(t, m.logFile, entries...)

	m.cursor = "release/build"
	send(m, tea.KeyMsg{Type: tea.KeyEnter}) // open at the top
	if m.logView.vp.YOffset != 0 {
		t.Fatalf("YOffset = %d, want it opened at the top", m.logView.vp.YOffset)
	}
	send(m, tea.KeyMsg{Type: tea.KeyEnter}) // still a long way from the end
	if m.logView.path != "release/build" || m.logView.vp.YOffset == 0 {
		t.Fatalf("enter should have paged down, not advanced: path=%q offset=%d", m.logView.path, m.logView.vp.YOffset)
	}
}

func TestLogPaneViewportNavigation(t *testing.T) {
	m := browseModel(t)
	m.width, m.height = 80, 10 // body of 6 lines
	wideTail := "TAIL_MARKER_AT_END"
	wideMsg := strings.Repeat("x", 90) + wideTail
	entries := make([][2]string, 0, 30)
	entries = append(entries, [2]string{"release/build", wideMsg})
	for i := 1; i < 30; i++ {
		entries = append(entries, [2]string{"release/build", fmt.Sprintf("line-%02d", i)})
	}
	writeFlow(t, m.logFile, entries...)

	m.cursor = "release/build"
	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.logView.vp.AtTop() {
		t.Fatalf("YOffset = %d, want top on open", m.logView.vp.YOffset)
	}

	out := m.View()
	for _, want := range []string{"g/G top/bottom", "q/esc back"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log view footer missing %q:\n%s", want, out)
		}
	}

	// G / g jump to bottom and top.
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("G")})
	if !m.logView.vp.AtBottom() || m.logView.vp.YOffset == 0 {
		t.Fatalf("G did not jump to bottom: offset=%d atBottom=%v", m.logView.vp.YOffset, m.logView.vp.AtBottom())
	}
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	if !m.logView.vp.AtTop() {
		t.Fatalf("g did not jump to top: offset=%d", m.logView.vp.YOffset)
	}

	// end / home jump to bottom and top.
	send(m, tea.KeyMsg{Type: tea.KeyEnd})
	if !m.logView.vp.AtBottom() {
		t.Fatalf("end did not jump to bottom: offset=%d", m.logView.vp.YOffset)
	}
	send(m, tea.KeyMsg{Type: tea.KeyHome})
	if !m.logView.vp.AtTop() {
		t.Fatalf("home did not jump to top: offset=%d", m.logView.vp.YOffset)
	}

	// d / u half-page down and up.
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	if m.logView.vp.YOffset <= 0 || m.logView.vp.AtBottom() {
		t.Fatalf("d did not half-page down: offset=%d", m.logView.vp.YOffset)
	}
	send(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("u")})
	if !m.logView.vp.AtTop() {
		t.Fatalf("u did not half-page back to top: offset=%d", m.logView.vp.YOffset)
	}

	// pgdown / pgup full-page down and up.
	send(m, tea.KeyMsg{Type: tea.KeyPgDown})
	if m.logView.vp.YOffset != 6 {
		t.Fatalf("pgdown offset = %d, want 6", m.logView.vp.YOffset)
	}
	send(m, tea.KeyMsg{Type: tea.KeyPgUp})
	if !m.logView.vp.AtTop() {
		t.Fatalf("pgup did not return to top: offset=%d", m.logView.vp.YOffset)
	}

	// Horizontal pan right reveals the tail of a wide line; pan left hides it again.
	if strings.Contains(m.View(), wideTail) {
		t.Fatalf("wide line tail should be clipped before horizontal pan")
	}
	for i := 0; i < 20; i++ {
		send(m, tea.KeyMsg{Type: tea.KeyRight})
	}
	if !strings.Contains(m.View(), wideTail) {
		t.Fatalf("panning right did not reveal %q:\n%s", wideTail, m.View())
	}
	for i := 0; i < 20; i++ {
		send(m, tea.KeyMsg{Type: tea.KeyLeft})
	}
	if strings.Contains(m.View(), wideTail) {
		t.Fatalf("panning left did not return to column 0")
	}
}

func TestOpenLogFollowsAGrowingFileOnTick(t *testing.T) {
	m := browseModel(t)
	m.finished = false // the run is still going
	m.height = 6
	writeFlow(t, m.logFile,
		[2]string{"release/build", "a"},
		[2]string{"release/build", "b"},
	)
	m.cursor = "release/build"
	send(m, tea.KeyMsg{Type: tea.KeyEnter})
	send(m, tea.KeyMsg{Type: tea.KeyEnd}) // pin to the end

	entries := make([][2]string, 0, 7)
	for _, s := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		entries = append(entries, [2]string{"release/build", s})
	}
	writeFlow(t, m.logFile, entries...)
	send(m, tickMsg(time.Now()))

	if got := len(m.logView.lines); got != 7 {
		t.Fatalf("tick did not reload the growing log: %d lines", got)
	}
	if !m.logView.vp.AtBottom() {
		t.Fatalf("a log followed to the end should stay pinned: offset=%d", m.logView.vp.YOffset)
	}
}

func TestBrowseViewDrawsEveryRowWithACursorMarker(t *testing.T) {
	m := browseModel(t)
	out := m.View()
	for _, want := range []string{"release", "build", "publish", "▸"} {
		if !strings.Contains(out, want) {
			t.Fatalf("browse view missing %q:\n%s", want, out)
		}
	}
}

func TestRunStartedCarriesTheRunLogFile(t *testing.T) {
	m := newModel(nil)
	m.apply(history.Event{Kind: history.RunStarted, LogPath: "/logs/run/flow.log"})
	if m.logFile != "/logs/run/flow.log" {
		t.Fatalf("logFile = %q, want it set from RunStarted", m.logFile)
	}
}

func TestCombinedLinePathReadsTheThirdField(t *testing.T) {
	got := combinedLinePath("12:00:00.000 INFO  release/build            compiling ./...  now")
	if got != "release/build" {
		t.Fatalf("combinedLinePath = %q, want release/build", got)
	}
	if combinedLinePath("garbage") != "" {
		t.Fatalf("combinedLinePath on a short line should be empty")
	}
}
