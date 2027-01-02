package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wlimbok/sillo/graph"
	"github.com/wlimbok/sillo/ir"
	"github.com/wlimbok/sillo/objects"
	"github.com/wlimbok/sillo/storer"
)

func componentRunBody(body []byte) ([]byte, bool, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return body, false, nil
	}
	if _, ok := fields["root"]; !ok {
		return body, false, nil
	}
	if _, ok := fields["entry"]; ok {
		return body, false, nil
	}
	wrapper := map[string]any{
		"version": "v1",
		"entry":   "run-entry",
		"exit":    "run-exit",
		"nodes": []any{
			map[string]any{
				"name":    "run-entry",
				"actor":   map[string]any{"id": "Pass"},
				"options": map[string]any{"next": []any{"run-component", "run-exit"}},
			},
			map[string]any{"name": "run-exit", "actor": map[string]any{"id": "Pass"}},
			map[string]any{"name": "run-component", "component": json.RawMessage(body)},
		},
	}
	raw, err := json.Marshal(wrapper)
	if err != nil {
		return nil, false, err
	}
	return raw, true, nil
}

func componentCompileError(err error) error {
	msg := err.Error()
	for _, prefix := range []string{
		"invalid node run-component: invalid component: ",
		"invalid component run-component: ",
		"build component run-component: ",
	} {
		if strings.HasPrefix(msg, prefix) {
			return fmt.Errorf("%s", msg[len(prefix):])
		}
	}
	return err
}

func componentShellEvent(event graph.Event) bool {
	executor := ""
	nodePath := false
	if event.Meta != nil {
		if value, ok := event.Meta["_executor"]; ok {
			executor = objects.ValueTo[string](value)
		}
		_, nodePath = event.Meta["_node_path"]
	}
	switch executor {
	case "run-entry", "run-exit", graph.START, graph.END:
		return true
	}
	if nodePath {
		return false
	}
	return event.Name == graph.START || event.Name == graph.END
}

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
	_ = dropRunDirs(graphDir, nil)
	body, component, err := componentRunBody(body)
	if err != nil {
		return err
	}
	compiled, err := ir.NewBuiltin().CompileJSON(body)
	if err != nil {
		if component {
			return componentCompileError(err)
		}
		return err
	}
	cfg := loaded.graphConfig()
	var store *storer.File
	if !setting.noPersist {
		store = storer.NewFile(graphDir)
		cfg.Storer = store
	}
	run := compiled.Launch(cfg)
	state := &runFiles{raw: loaded.raw, graphDir: graphDir, stdout: stdout, store: store, setting: setting, component: component}
	defer state.close()
	err = run.Range(func(event graph.Event) {
		state.observe(run, event)
	})
	if err != nil {
		return err
	}
	if !state.opened {
		return state.startErr
	}
	return state.configErr
}

type runFiles struct {
	raw       map[string]any
	graphDir  string
	stdout    io.Writer
	store     *storer.File
	setting   toolSetting
	runID     string
	runDir    string
	events    *os.File
	stopSock  func()
	opened    bool
	component bool
	startErr  error
	configErr error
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

func (state *runFiles) observe(run *graph.Run, event graph.Event) {
	if state.runID == "" {
		state.runID = rootRunID(event)
	}
	if state.runID == "" {
		return
	}
	if !state.opened {
		if err := state.open(run); err != nil {
			state.startErr = err
		} else {
			state.startErr = nil
		}
	}
	var sink *os.File
	if state.opened && !state.setting.noPersist && !state.setting.eventsNoPersist {
		sink = state.events
	}
	if (!state.component || !componentShellEvent(event)) && state.setting.visible(event.Name) {
		_ = writeEvent(state.stdout, sink, event)
	}
	if !state.opened || state.setting.noPersist || state.store == nil {
		return
	}
	checkpointID, ok := storeSucceeded(event)
	if !ok {
		return
	}
	if objects.ValueTo[string](event.Meta["_run_id"]) == state.runID {
		if err := patchRunConfig(filepath.Join(state.runDir, "config.json"), threadIDOf(event), checkpointID); err != nil {
			state.configErr = err
		} else {
			state.configErr = nil
		}
	}
	if state.setting.limit == nil {
		return
	}
	graphID := ""
	if event.Meta != nil {
		graphID = objects.ValueTo[string](event.Meta["_graph_id"])
	}
	dropped, _ := state.store.KeepLatest(context.Background(), graphID, threadIDOf(event), *state.setting.limit)
	_ = state.dropRuns(dropped)
}

func (state *runFiles) open(run *graph.Run) error {
	state.runDir = filepath.Join(state.graphDir, "runs", state.runID)
	if err := os.MkdirAll(state.runDir, 0o700); err != nil {
		return err
	}
	if !state.setting.noPersist {
		encoded, err := json.Marshal(state.raw)
		if err != nil {
			return err
		}
		if err := writeAtomic(filepath.Join(state.runDir, "config.json"), encoded, 0o600); err != nil {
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
	state.opened = true
	return nil
}

func (state *runFiles) dropRuns(ids []string) error {
	return dropRunDirs(state.graphDir, ids)
}

func dropRunDirs(graphDir string, ids []string) error {
	pendingPath := filepath.Join(graphDir, "runs", ".pending")
	existing, err := readRunIDs(pendingPath)
	if err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(existing)+len(ids))
	var valid []string
	var errs []error
	for _, id := range append(append([]string{}, existing...), ids...) {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\\n\r") {
			errs = append(errs, fmt.Errorf("run id is invalid"))
			continue
		}
		valid = append(valid, id)
	}
	if err := writeRunIDs(pendingPath, valid); err != nil {
		return errors.Join(append(errs, err)...)
	}
	store := storer.NewFile(graphDir)
	var failed []string
	for _, id := range valid {
		referenced, err := store.HasRun(id)
		if err != nil {
			failed = append(failed, id)
			errs = append(errs, err)
			continue
		}
		if referenced {
			continue
		}
		if socketConnects(filepath.Join("runs", id, "socket")) {
			failed = append(failed, id)
			continue
		}
		if err := os.RemoveAll(filepath.Join(graphDir, "runs", id)); err != nil {
			failed = append(failed, id)
			errs = append(errs, err)
		}
	}
	if err := writeRunIDs(pendingPath, failed); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func readRunIDs(path string) ([]string, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	text := strings.TrimRight(string(body), "\n")
	if text == "" {
		return nil, nil
	}
	var ids []string
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			ids = append(ids, line)
		}
	}
	return ids, nil
}

func writeRunIDs(path string, ids []string) error {
	if len(ids) == 0 {
		err := os.Remove(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeAtomic(path, []byte(strings.Join(ids, "\n")+"\n"), 0o600)
}
