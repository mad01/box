package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mad01/box/internal/boardconfig"
	"github.com/mad01/box/internal/source"
)

func TestBoardRejectsAFileItCannotUseAsAUsageError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "board.yaml")
	if err := os.WriteFile(path, []byte("layout: {columns: [a]}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := runBoard(path)
	if !errors.Is(err, ErrUsage) || !errors.Is(err, boardconfig.ErrInvalid) {
		t.Errorf("runBoard = %v, want a usage error that wraps boardconfig.ErrInvalid", err)
	}
}

func TestBoardRefusesAnEmitEventAsAUsageError(t *testing.T) {
	path := filepath.Join(boardFolder(t, emitBoard), "board.yaml")
	if err := runBoard(path); !errors.Is(err, ErrUsage) ||
		!strings.Contains(
			err.Error(),
			"panels.todo.on.triage.emit: sends an event of a Rex block",
		) {
		t.Errorf("runBoard = %v, want a usage error that names the emit event", err)
	}
}

func TestBoardReportsAMissingFileAsAnError(t *testing.T) {
	err := runBoard(filepath.Join(t.TempDir(), "none.yaml"))
	if err == nil || errors.Is(err, ErrUsage) {
		t.Errorf("runBoard = %v, want an error that is not a usage error", err)
	}
}

func TestBoardWantsOneFile(t *testing.T) {
	for _, args := range [][]string{{"board"}, {"board", "a.yaml", "b.yaml"}} {
		c := root()
		c.SetArgs(args)
		if err := c.Execute(); !errors.Is(err, ErrUsage) {
			t.Errorf("cards %v = %v, want a usage error", args, err)
		}
	}
}

// TestBoardStopWaitsForWhatACommandStarted pins a choice: the end of a board
// waits for the processes its commands left in the background, for up to a
// second, and then kills them. It used to leave them running.
func TestBoardStopWaitsForWhatACommandStarted(t *testing.T) {
	const file = `
layout: {columns: [a, b]}
panels:
  a: {show: list, input: {run: [sh, list.sh]}}
  b: {show: feed, input: {follow: log.jsonl}}
`
	for _, tc := range []struct {
		name, onTerm string // what the process in the background does on SIGTERM
		cleansUp     bool
	}{
		{"it cleans up", `sleep 0.3; touch cleaned; exit`, true},
		{"it ignores SIGTERM", ``, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			// Short sleeps, since a shell runs a trap only between commands. They
			// take 30 seconds, longer than waitGroupEnds waits.
			script := `(trap '` + tc.onTerm + `' TERM; echo $$ >group
n=600; while [ $((n -= 1)) -gt 0 ]; do sleep 0.05; done) >/dev/null 2>&1 &
wait`
			if err := os.WriteFile(filepath.Join(dir, "list.sh"), []byte(script), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := boardconfig.Parse([]byte(file), dir)
			if err != nil {
				t.Fatal(err)
			}
			stop := startSources(cfg, boardHost{}, func(tea.Msg) {})
			group := waitForGroupFile(t, filepath.Join(dir, "group"))

			began := time.Now()
			stop()
			if took := time.Since(began); took > 2*time.Second {
				t.Errorf("the stop took %v, want about a second at most", took)
			}
			if _, err := os.Stat(filepath.Join(dir, "cleaned")); tc.cleansUp && err != nil {
				t.Errorf("the stop did not wait for the process to clean up: %v", err)
			}
			waitGroupEnds(t, group)
		})
	}
}

func TestSourceSpec(t *testing.T) {
	const file = `
layout: {columns: [a, b]}
panels:
  a: {show: list, input: {run: "ls | head"}}
  b: {show: feed, input: {follow: log.jsonl, last: 5, through: [jq, -c, .]}}
`
	dir := t.TempDir()
	cfg, err := boardconfig.Parse([]byte(file), dir)
	if err != nil {
		t.Fatal(err)
	}
	run := sourceSpec(cfg.Panels[0].Input, cfg.Dir)
	if want := []string{"sh", "-c", "ls | head"}; !slices.Equal(run.Run, want) || run.Dir != dir ||
		run.Follow != "" {
		t.Errorf("run spec = %+v, want Run %v in %s", run, want, dir)
	}
	if run.Refresh != nil || run.Restart != 0 {
		t.Errorf("run spec = %+v, want no refresh and no restart", run)
	}
	follow := sourceSpec(cfg.Panels[1].Input, cfg.Dir)
	want := source.Spec{
		Follow:  filepath.Join(dir, "log.jsonl"),
		Last:    5,
		Through: []string{"jq", "-c", "."},
		Dir:     dir,
	}
	if follow.Follow != want.Follow || follow.Last != want.Last ||
		!slices.Equal(follow.Through, want.Through) || follow.Dir != want.Dir || follow.Run != nil {
		t.Errorf("follow spec = %+v, want %+v", follow, want)
	}
}

func TestSourceSpecOfARefreshAndAStream(t *testing.T) {
	const file = `
layout: {columns: [a, b]}
panels:
  a:
    show: list
    input:
      run: [list.sh]
      refresh:
        - changed: [inbox.json, state/]
        - stream: "gh-events | cat"
        - every: 5m
      settle: 50ms
  b: {show: feed, input: {stream: [tail.sh, -f], restart: 5s}}
`
	dir := t.TempDir()
	cfg, err := boardconfig.Parse([]byte(file), dir)
	if err != nil {
		t.Fatal(err)
	}
	r := sourceSpec(cfg.Panels[0].Input, cfg.Dir).Refresh
	if r == nil {
		t.Fatal("run spec has no refresh")
	}
	changed := []string{filepath.Join(dir, "inbox.json"), filepath.Join(dir, "state")}
	if !slices.Equal(r.Changed, changed) || r.Every != 5*time.Minute ||
		r.Settle != 50*time.Millisecond || len(r.Streams) != 1 ||
		!slices.Equal(r.Streams[0], []string{"sh", "-c", "gh-events | cat"}) {
		t.Errorf("refresh = %+v, want changed %v, one sh stream, every 5m, settle 50ms", r, changed)
	}
	stream := sourceSpec(cfg.Panels[1].Input, cfg.Dir)
	if !slices.Equal(stream.Run, []string{"tail.sh", "-f"}) || stream.Restart != 5*time.Second ||
		stream.Refresh != nil || stream.Follow != "" {
		t.Errorf("stream spec = %+v, want Run tail.sh -f with restart 5s", stream)
	}
}
