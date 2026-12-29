package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/wlimbok/sillo/graph"
	"github.com/wlimbok/sillo/objects"
)

type callRequest struct {
	Method string       `json:"method"`
	RunID  string       `json:"runId,omitempty"`
	Target string       `json:"target,omitempty"`
	Mails  []graph.Mail `json:"mails,omitempty"`
}

type callResponse struct {
	Frames []graph.FrameInfo `json:"frames,omitempty"`
	Error  string            `json:"error,omitempty"`
}

type frameJSON struct {
	Id       string `json:"id"`
	Name     string `json:"name"`
	Des      string `json:"des"`
	Mark     string `json:"mark"`
	ParentId string `json:"parentId"`
	Dock     string `json:"dock"`
	Path     []int  `json:"path"`
	Status   int    `json:"status"`
	Async    bool   `json:"async"`
	Error    string `json:"error"`
}

func framesJSON(frames []graph.FrameInfo) []frameJSON {
	out := make([]frameJSON, len(frames))
	for i, frame := range frames {
		path := frame.Path
		if path == nil {
			path = []int{}
		}
		out[i] = frameJSON{
			Id: frame.Id, Name: frame.Name, Des: frame.Des, Mark: frame.Mark,
			ParentId: frame.ParentId, Dock: frame.Dock, Path: path,
			Status: frame.Status, Async: frame.Async, Error: frame.Error,
		}
	}
	return out
}

func serveRun(socketPath string, run *graph.Run) (func(), error) {
	if err := os.Remove(socketPath); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		listener.Close()
		os.Remove(socketPath)
		return nil, err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go handleConn(conn, run)
		}
	}()
	return func() {
		listener.Close()
		os.Remove(socketPath)
	}, nil
}

func handleConn(conn net.Conn, run *graph.Run) {
	defer conn.Close()
	var request callRequest
	if err := json.NewDecoder(conn).Decode(&request); err != nil {
		if err != io.EOF {
			json.NewEncoder(conn).Encode(callResponse{Error: err.Error()})
		}
		return
	}
	response := dispatch(run, request)
	json.NewEncoder(conn).Encode(response)
}

func dispatch(run *graph.Run, request callRequest) callResponse {
	switch request.Method {
	case "post":
		if err := run.Post(request.RunID, request.Target, request.Mails...); err != nil {
			return callResponse{Error: err.Error()}
		}
	case "frames":
		frames, err := run.Frames(request.RunID)
		if err != nil {
			return callResponse{Error: err.Error()}
		}
		return callResponse{Frames: frames}
	case "cancel":
		run.Cancel()
	case "suspend":
		run.Suspend()
	default:
		return callResponse{Error: "unknown method"}
	}
	return callResponse{}
}

func callRun(socketPath string, request callRequest) (callResponse, error) {
	conn, err := net.DialTimeout("unix", socketPath, time.Second)
	if err != nil {
		return callResponse{}, err
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return callResponse{}, err
	}
	var response callResponse
	if err := json.NewDecoder(conn).Decode(&response); err != nil {
		return callResponse{}, err
	}
	return response, nil
}

func liveRuns(runs string) ([]string, error) {
	entries, err := os.ReadDir(runs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var live []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		socketPath := filepath.Join(runs, entry.Name(), "socket")
		conn, err := net.DialTimeout("unix", socketPath, 200*time.Millisecond)
		if err != nil {
			os.Remove(socketPath)
			continue
		}
		conn.Close()
		live = append(live, entry.Name())
	}
	return live, nil
}

type eventJSON struct {
	Name string                    `json:"name"`
	Data map[string]*objects.Value `json:"data"`
	Meta map[string]*objects.Value `json:"meta"`
}

func writeEvent(out io.Writer, file *os.File, event graph.Event) error {
	body, err := json.Marshal(eventJSON{Name: event.Name, Data: event.Data, Meta: event.Meta})
	if err != nil {
		return err
	}
	body = append(body, '\n')
	var errs []error
	if _, err := out.Write(body); err != nil {
		errs = append(errs, err)
	}
	if file != nil {
		if err := appendEventLine(file, body); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func appendEventLine(file *os.File, line []byte) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	before := info.Size()
	n, werr := file.Write(line)
	if n == len(line) {
		return nil
	}
	if n > 0 {
		if terr := file.Truncate(before); terr != nil {
			if werr == nil {
				werr = fmt.Errorf("event write was short")
			}
			return fmt.Errorf("%w; truncate events: %v", werr, terr)
		}
	}
	if werr == nil {
		return fmt.Errorf("event write was short")
	}
	return werr
}

func openEvents(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}

func patchRunConfig(path, threadID, checkpointID string) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	raw, err := decodeJSONObject(body)
	if err != nil {
		return err
	}
	if raw == nil {
		raw = map[string]any{}
	}
	raw["threadId"] = threadID
	raw["checkpointId"] = checkpointID
	delete(raw, "input")
	delete(raw, "mails")
	delete(raw, "resumeInput")
	delete(raw, "resumeMails")
	updated, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	return writeAtomic(path, updated, 0o600)
}

func storeSucceeded(event graph.Event) (string, bool) {
	if event.Name != graph.StoreEvent {
		return "", false
	}
	if !objects.ValueTo[bool](event.Data["success"]) {
		return "", false
	}
	return objects.ValueTo[string](event.Data["checkpointId"]), true
}

func rootRunID(event graph.Event) string {
	if event.Meta == nil {
		return ""
	}
	if _, child := event.Meta["_parent_run_id"]; child {
		return ""
	}
	return objects.ValueTo[string](event.Meta["_run_id"])
}

func threadIDOf(event graph.Event) string {
	if event.Meta == nil {
		return ""
	}
	return objects.ValueTo[string](event.Meta["_thread_id"])
}

func socketConnects(path string) bool {
	conn, err := net.DialTimeout("unix", path, 200*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func writeAtomic(path string, body []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
