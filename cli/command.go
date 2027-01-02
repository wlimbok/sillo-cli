package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

func Main(args []string, stdout, stderr io.Writer) int {
	helpAsked, builtinCmd := langTarget(args)
	language := "en"
	if helpAsked || builtinCmd {
		var err error
		language, args, err = splitLang(args)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else if hasLang(args) {
		fmt.Fprintln(stderr, "unknown argument --lang")
		return 1
	}
	if command, ok := helpCommand(args); ok {
		fmt.Fprint(stdout, helpText(command, language))
		return 0
	}
	if versionCommand(args) {
		fmt.Fprintln(stdout, Version)
		return 0
	}
	if len(args) < 1 {
		fmt.Fprintln(stderr, "usage: sillo run|post|frames|cancel|suspend|live|draw|test <file>")
		fmt.Fprintln(stderr, "       sillo builtins [id]")
		fmt.Fprintln(stderr, "       sillo catalog [id]")
		fmt.Fprintln(stderr, "       sillo update")
		return 1
	}
	err := dispatchCommand(args, language, stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func helpCommand(args []string) (string, bool) {
	asked := false
	command := ""
	for _, arg := range args {
		switch arg {
		case "-h", "--help":
			asked = true
		case "run", "post", "frames", "cancel", "suspend", "live", "draw", "builtins", "catalog", "update", "test":
			if command == "" {
				command = arg
			}
		}
	}
	if !asked {
		return "", false
	}
	return command, true
}

func versionCommand(args []string) bool {
	return len(args) == 1 && (args[0] == "-v" || args[0] == "--version")
}

func langTarget(args []string) (bool, bool) {
	helpAsked := false
	var command string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--lang":
			i++
		case "-h", "--help":
			helpAsked = true
		default:
			if command == "" && len(args[i]) > 0 && args[i][0] != '-' {
				command = args[i]
			}
		}
	}
	return helpAsked, command == "builtins"
}

func hasLang(args []string) bool {
	for _, arg := range args {
		if arg == "--lang" {
			return true
		}
	}
	return false
}

func splitLang(args []string) (string, []string, error) {
	language := "en"
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] != "--lang" {
			rest = append(rest, args[i])
			continue
		}
		if i+1 >= len(args) {
			return "", nil, fmt.Errorf("missing value for --lang")
		}
		i++
		switch args[i] {
		case "zh", "en":
			language = args[i]
		default:
			return "", nil, fmt.Errorf("invalid language %q", args[i])
		}
	}
	return language, rest, nil
}

func dispatchCommand(args []string, language string, stdout, stderr io.Writer) error {
	command := args[0]
	rest := args[1:]
	switch command {
	case "run":
		graphPath, configPath, overrides, noPersist, err := parseRunArgs(rest)
		if err != nil {
			return err
		}
		return executeRun(graphPath, configPath, overrides, noPersist, stdout)
	case "post", "frames", "cancel", "suspend":
		return executeCall(command, rest, stdout)
	case "live":
		return executeLive(rest, stdout)
	case "draw":
		return executeDraw(rest, stdout, stderr)
	case "builtins":
		return executeBuiltins(rest, language, stdout)
	case "catalog":
		return executeCatalog(rest, stdout)
	case "update":
		if len(rest) != 0 {
			return fmt.Errorf("unexpected argument %q", rest[0])
		}
		return executeUpdate(stdout)
	case "test":
		return executeTest(rest, stdout, stderr)
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func executeLive(args []string, stdout io.Writer) error {
	var graphPath string
	for _, arg := range args {
		if len(arg) >= 2 && arg[0] == '-' {
			return fmt.Errorf("unknown argument %s", arg)
		}
		if graphPath != "" {
			return fmt.Errorf("unexpected argument %q", arg)
		}
		graphPath = arg
	}
	if graphPath == "" {
		return fmt.Errorf("graph file is required")
	}
	graphPath, err := filepath.Abs(graphPath)
	if err != nil {
		return err
	}
	if err := os.Chdir(filepath.Dir(graphPath)); err != nil {
		return err
	}
	live, err := liveRuns("runs")
	if err != nil {
		return err
	}
	sort.Strings(live)
	for _, id := range live {
		if _, err := fmt.Fprintln(stdout, id); err != nil {
			return err
		}
	}
	return nil
}

func parseRunArgs(args []string) (string, string, map[string]json.RawMessage, *bool, error) {
	var graphPath, configPath string
	var noPersist *bool
	overrides := map[string]json.RawMessage{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if len(arg) < 3 || arg[:2] != "--" {
			if graphPath != "" {
				return "", "", nil, nil, fmt.Errorf("unexpected argument %q", arg)
			}
			graphPath = arg
			continue
		}
		if arg == "--no-persist" {
			value := true
			if i+1 < len(args) && (args[i+1] == "true" || args[i+1] == "false") {
				i++
				value = args[i] == "true"
			}
			noPersist = &value
			continue
		}
		if i+1 >= len(args) {
			return "", "", nil, nil, fmt.Errorf("missing value for %s", arg)
		}
		i++
		value := args[i]
		switch arg {
		case "--config":
			configPath = value
		case "--thread-id":
			encoded, _ := json.Marshal(value)
			overrides["threadId"] = encoded
		case "--checkpoint-id":
			encoded, _ := json.Marshal(value)
			overrides["checkpointId"] = encoded
		case "--input":
			overrides["input"] = json.RawMessage(value)
		case "--mails":
			overrides["mails"] = json.RawMessage(value)
		case "--resume-input":
			overrides["resumeInput"] = json.RawMessage(value)
		case "--resume-mails":
			overrides["resumeMails"] = json.RawMessage(value)
		case "--meta":
			overrides["meta"] = json.RawMessage(value)
		case "--slot":
			overrides["slot"] = json.RawMessage(value)
		case "--execution-policy":
			overrides["executionPolicy"] = json.RawMessage(value)
		case "--checkpoint-policy":
			overrides["checkpointPolicy"] = json.RawMessage(value)
		default:
			return "", "", nil, nil, fmt.Errorf("unknown argument %s", arg)
		}
	}
	if graphPath == "" {
		return "", "", nil, nil, fmt.Errorf("graph file is required")
	}
	return graphPath, configPath, overrides, noPersist, nil
}

func executeCall(command string, args []string, stdout io.Writer) error {
	var graphPath, runID, layer, target, mailsText string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if len(arg) < 3 || arg[:2] != "--" {
			if graphPath != "" {
				return fmt.Errorf("unexpected argument %q", arg)
			}
			graphPath = arg
			continue
		}
		if i+1 >= len(args) {
			return fmt.Errorf("missing value for %s", arg)
		}
		i++
		switch arg {
		case "--run":
			runID = args[i]
		case "--run-id":
			layer = args[i]
		case "--target":
			target = args[i]
		case "--mails":
			mailsText = args[i]
		default:
			return fmt.Errorf("unknown argument %s", arg)
		}
	}
	if graphPath == "" {
		return fmt.Errorf("graph file is required")
	}
	graphPath, err := filepath.Abs(graphPath)
	if err != nil {
		return err
	}
	graphDir := filepath.Dir(graphPath)
	if err := os.Chdir(graphDir); err != nil {
		return err
	}
	if runID == "" {
		live, err := liveRuns("runs")
		if err != nil {
			return err
		}
		if len(live) != 1 {
			return fmt.Errorf("run is not unique")
		}
		runID = live[0]
	}
	request := callRequest{Method: command, RunID: layer, Target: target}
	if mailsText != "" {
		if err := json.Unmarshal([]byte(mailsText), &request.Mails); err != nil {
			return fmt.Errorf("mails are invalid: %w", err)
		}
	}
	socketPath := filepath.Join("runs", runID, "socket")
	response, err := callRun(socketPath, request)
	if err != nil {
		os.Remove(socketPath)
		return err
	}
	if response.Error != "" {
		body, err := json.Marshal(response)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, string(body))
		return err
	}
	if command == "frames" {
		body, err := json.Marshal(struct {
			Frames []frameJSON `json:"frames"`
		}{Frames: framesJSON(response.Frames)})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, string(body))
		return err
	}
	return nil
}
