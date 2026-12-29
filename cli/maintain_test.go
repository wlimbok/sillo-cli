package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPatchKeepsLargeInteger(t *testing.T) {
	loaded, err := parseConfig([]byte(`{"slot":{"n":9007199254740993},"input":{}}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body, err := json.Marshal(loaded.raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := patchRunConfig(path, "thread-1", "cp-1"); err != nil {
		t.Fatal(err)
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(updated, []byte("9007199254740993")) {
		t.Fatalf("config: %s", updated)
	}
	if bytes.Contains(updated, []byte("input")) {
		t.Fatalf("input remained: %s", updated)
	}
	if !bytes.Contains(updated, []byte(`"threadId":"thread-1"`)) || !bytes.Contains(updated, []byte(`"checkpointId":"cp-1"`)) {
		t.Fatalf("config: %s", updated)
	}
}

func TestDropRunDirsRemovesUnreferencedRun(t *testing.T) {
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(dir, "runs", "run-old")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "config.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := dropRunDirs(dir, []string{"run-old"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(runDir); !os.IsNotExist(err) {
		t.Fatalf("unreferenced run remained: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := dropRunDirs(dir, []string{"a/b"}); err == nil {
		t.Fatal("invalid run id was accepted")
	}
	if err := dropRunDirs(dir, []string{"."}); err == nil {
		t.Fatal("dot run id was accepted")
	}
	if err := dropRunDirs(dir, []string{".."}); err == nil {
		t.Fatal("parent run id was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Fatal(err)
	}
	if err := dropRunDirs(dir, nil); err != nil {
		t.Fatalf("invalid id stuck: %v", err)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) {
	return 0, fmt.Errorf("stdout closed")
}

func TestRunUpdatesConfigWhenStdoutFails(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	graph := []byte(`{
	  "version": "v1",
	  "id": "stdout-fail",
	  "entry": "done",
	  "exit": "done",
	  "contract": {"inputs": {}, "outputs": {}},
	  "nodes": [{"name": "done", "actor": {"id": "Pass"}}]
	}`)
	if err := os.WriteFile(filepath.Join(dir, "graph.json"), graph, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := executeRun(filepath.Join(dir, "graph.json"), "", nil, nil, failWriter{}); err != nil {
		t.Fatal(err)
	}
	runEntries, err := os.ReadDir(filepath.Join(dir, "runs"))
	if err != nil {
		t.Fatal(err)
	}
	var runDir string
	for _, entry := range runEntries {
		if entry.IsDir() {
			runDir = filepath.Join(dir, "runs", entry.Name())
		}
	}
	if runDir == "" {
		t.Fatal("no run directory")
	}
	config, err := os.ReadFile(filepath.Join(runDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	eventBody, err := os.ReadFile(filepath.Join(runDir, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(eventBody) == 0 {
		t.Fatal("events file is empty")
	}
	threads, err := os.ReadDir(filepath.Join(dir, "threads", "stdout-fail"))
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 1 {
		t.Fatalf("thread lists: %d", len(threads))
	}
	list, err := os.ReadFile(filepath.Join(dir, "threads", "stdout-fail", threads[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(list), "\n"), "\n")
	checkpointID, _, ok := strings.Cut(lines[len(lines)-1], " ")
	if !ok || checkpointID == "" {
		t.Fatalf("list: %q", list)
	}
	if !bytes.Contains(config, []byte(checkpointID)) {
		t.Fatalf("config %s does not contain %s", config, checkpointID)
	}
}

func TestDropRunDirsKeepsLiveSocketUntilItCloses(t *testing.T) {
	dir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	id := "run-live"
	runDir := filepath.Join(dir, "runs", id)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join("runs", id, "socket"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	if err := dropRunDirs(dir, []string{id}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(runDir); err != nil {
		t.Fatalf("live run was removed: %v", err)
	}
	pending, err := os.ReadFile(filepath.Join(dir, "runs", ".pending"))
	if err != nil {
		t.Fatal(err)
	}
	if string(pending) != id+"\n" {
		t.Fatalf("pending: %q", pending)
	}
	listener.Close()
	if err := dropRunDirs(dir, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(runDir); !os.IsNotExist(err) {
		t.Fatalf("run remained after the socket closed: %v", err)
	}
}

func TestDropRunDirsKeepsReferencedRun(t *testing.T) {
	dir := t.TempDir()
	id := "run-kept"
	runDir := filepath.Join(dir, "runs", id)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "threads", "graph"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "threads", "graph", "thread"), []byte("cp "+id+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := dropRunDirs(dir, []string{id}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(runDir); err != nil {
		t.Fatalf("referenced run was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "runs", ".pending")); !os.IsNotExist(err) {
		t.Fatalf("referenced run stayed pending: %v", err)
	}
}
