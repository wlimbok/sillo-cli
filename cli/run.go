package cli

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/wlimbok/sillo/graph"
	"github.com/wlimbok/sillo/ir"
	"github.com/wlimbok/sillo/objects"
	"github.com/wlimbok/sillo/storer"
)

func executeRun(graphPath, configPath string, overrides map[string]json.RawMessage, noPersist *bool, stdout io.Writer) error {
	graphPath, err := filepath.Abs(graphPath)
	if err != nil {
		return err
	}
	graphDir := filepath.Dir(graphPath)
	loaded, _, err := loadConfig(graphPath, configPath, overrides)
	if err != nil {
		return err
	}
	body, err := os.ReadFile(graphPath)
	if err != nil {
		return err
	}
	body, err = expandFileRefs(body, graphPath)
	if err != nil {
		return err
	}
	setting, err := loadSettings(graphDir)
	if err != nil {
		return err
	}
	if noPersist != nil {
		setting.noPersist = *noPersist
	}
	if err := os.Chdir(graphDir); err != nil {
		return err
	}
	compiled, err := ir.NewBuiltin().CompileJSON(body)
	if err != nil {
		return err
	}
	cfg := loaded.graphConfig()
	var store *storer.File
	if !setting.noPersist {
		store = storer.NewFile(filepath.Join(graphDir, "checkpoints"))
		cfg.Storer = store
	}
	run := compiled.Launch(cfg)
	state := &runFiles{raw: loaded.raw, graphDir: graphDir, stdout: stdout, store: store, setting: setting}
	defer state.close()
	err = run.Range(func(event graph.Event) {
		if state.err != nil {
			return
		}
		state.err = state.observe(run, event)
	})
	if state.err != nil {
		return state.err
	}
	return err
}

type runFiles struct {
	raw      map[string]any
	graphDir string
	stdout   io.Writer
	store    *storer.File
	setting  toolSetting
	runID    string
	runDir   string
	events   *os.File
	stopSock func()
	opened   bool
	err      error
}

func (state *runFiles) close() {
	if state.events != nil {
		state.events.Close()
	}
	if state.stopSock != nil {
		state.stopSock()
	}
	if state.setting.noPersist && state.runDir != "" {
		entries, err := os.ReadDir(state.runDir)
		if err == nil && len(entries) == 0 {
			os.Remove(state.runDir)
		}
	}
}

func (state *runFiles) observe(run *graph.Run, event graph.Event) error {
	if state.runID == "" {
		state.runID = rootRunID(event)
	}
	if state.runID == "" {
		return nil
	}
	if !state.opened {
		if err := state.open(run); err != nil {
			return err
		}
	}
	var sink *os.File
	if !state.setting.noPersist && !state.setting.eventsNoPersist {
		sink = state.events
	}
	if state.setting.visible(event.Name) {
		if err := writeEvent(state.stdout, sink, event); err != nil {
			return err
		}
	}
	if state.setting.noPersist || state.store == nil {
		return nil
	}
	checkpointID, ok := storeSucceeded(event)
	if !ok {
		return nil
	}
	if objects.ValueTo[string](event.Meta["_run_id"]) == state.runID {
		if err := patchRunConfig(filepath.Join(state.runDir, "config.json"), threadIDOf(event), checkpointID); err != nil {
			return err
		}
	}
	if state.setting.limit == nil {
		return nil
	}
	graphID := ""
	if event.Meta != nil {
		graphID = objects.ValueTo[string](event.Meta["_graph_id"])
	}
	return state.store.KeepLatest(context.Background(), graphID, threadIDOf(event), *state.setting.limit)
}

func (state *runFiles) open(run *graph.Run) error {
	state.runDir = filepath.Join(state.graphDir, "runs", state.runID)
	if err := os.MkdirAll(state.runDir, 0o700); err != nil {
		return err
	}
	state.opened = true
	if !state.setting.noPersist {
		encoded, err := json.Marshal(state.raw)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(state.runDir, "config.json"), encoded, 0o600); err != nil {
			return err
		}
		events, err := openEvents(filepath.Join(state.runDir, "events.jsonl"))
		if err != nil {
			return err
		}
		state.events = events
	}
	stop, err := serveRun(filepath.Join("runs", state.runID, "socket"), run)
	if err != nil {
		if state.events != nil {
			state.events.Close()
			state.events = nil
		}
		return err
	}
	state.stopSock = stop
	return nil
}
