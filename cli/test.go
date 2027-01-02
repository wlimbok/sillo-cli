package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/wlimbok/sillo/graph"
	"github.com/wlimbok/sillo/ir"
	"github.com/wlimbok/sillo/objects"
)

const testSchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "description": "Cases run in order. An expected event matches an actual event of the same name when every written data and meta field matches. Objects compare only the listed keys. Arrays compare the whole value. Extra events do not fail a case. A name alone matches any event of that name. Write a field such as meta._executor to tell same-name events apart. Do not write _run_id, _task_id, or _op_id. They change on every run and are compared literally. threadId, checkpointId, resumeInput, resumeMails, and checkpointPolicy are not allowed. This command does not resume a run and does not post mail. The exit code is the command itself. A written report exits 0 even when a case failed.",
  "required": ["cases"],
  "properties": {
    "cases": {
      "type": "array",
      "minItems": 1,
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["name", "file", "expect"],
        "properties": {
          "name": {"type": "string", "minLength": 1},
          "file": {"type": "string", "minLength": 1, "description": "Path of the graph or component. A relative path is relative to the test file."},
          "config": {
            "type": "object",
            "additionalProperties": false,
            "description": "Launch config for this case. Omitted means {}. Do not resume and do not post mail.",
            "properties": {
              "input": {"type": "object"},
              "mails": {"type": "array"},
              "meta": {"type": "object"},
              "executionPolicy": {"type": "object"},
              "slot": {"type": "object"}
            }
          },
          "expect": {
            "type": "object",
            "additionalProperties": false,
            "required": ["status"],
            "properties": {
              "status": {"type": "string", "enum": ["completed", "failed", "nodeFailed", "suspended", "idle", "canceled"]},
              "events": {
                "type": "array",
                "items": {
                  "type": "object",
                  "additionalProperties": false,
                  "required": ["name"],
                  "properties": {
                    "name": {"type": "string", "minLength": 1},
                    "data": {"type": "object"},
                    "meta": {"type": "object"}
                  }
                }
              }
            }
          }
        }
      }
    }
  }
}`

const testExample = `{
  "cases": [
    {
      "name": "delivers",
      "file": "graph.json",
      "config": {
        "input": {
          "text": "hi"
        }
      },
      "expect": {
        "status": "completed",
        "events": [
          {
            "name": "__TASKEND__",
            "meta": {
              "_executor": "done"
            }
          }
        ]
      }
    }
  ]
}`

var testConfigKeys = map[string]struct{}{
	"input": {}, "mails": {}, "meta": {}, "executionPolicy": {}, "slot": {},
}

var testStatuses = map[string]struct{}{
	graph.RuntimeStatusCompleted:  {},
	graph.RuntimeStatusFailed:     {},
	graph.RuntimeStatusNodeFailed: {},
	graph.RuntimeStatusSuspended:  {},
	graph.RuntimeStatusIdle:       {},
	graph.RuntimeStatusCanceled:   {},
}

type testConfig struct {
	Input           map[string]*objects.Value `json:"input"`
	Mails           []graph.Mail              `json:"mails"`
	Meta            map[string]*objects.Value `json:"meta"`
	ExecutionPolicy *graph.ExecutionPolicy    `json:"executionPolicy"`
	Slot            map[string]any            `json:"slot"`
}

type testCaseFile struct {
	Name   string          `json:"name"`
	File   string          `json:"file"`
	Config json.RawMessage `json:"config"`
	Expect struct {
		Status string            `json:"status"`
		Events []json.RawMessage `json:"events"`
	} `json:"expect"`
}

type parsedCase struct {
	Name   string
	File   string
	Config graph.Config
	Expect parsedExpect
}

type parsedExpect struct {
	Status string
	Events []parsedEvent
}

type parsedEvent struct {
	Name    string
	Data    any
	Meta    any
	HasData bool
	HasMeta bool
}

type plainEvent struct {
	Name string         `json:"name"`
	Data map[string]any `json:"data"`
	Meta map[string]any `json:"meta"`
}

type testReport struct {
	Passed bool             `json:"passed"`
	Cases  []testCaseReport `json:"cases"`
}

type testCaseReport struct {
	Name     string        `json:"name"`
	Passed   bool          `json:"passed"`
	Failures []testFailure `json:"failures,omitempty"`
}

type testFailure struct {
	Where string `json:"where"`
	Want  any    `json:"want"`
	Got   any    `json:"got"`
}

type testLeaf struct {
	side string
	path string
	want any
}

func executeTest(args []string, stdout, stderr io.Writer) error {
	var path string
	for _, arg := range args {
		if len(arg) > 0 && arg[0] == '-' {
			return fmt.Errorf("unknown argument %s", arg)
		}
		if path != "" {
			return fmt.Errorf("unexpected argument %q", arg)
		}
		path = arg
	}
	if path == "" {
		return fmt.Errorf("test file is required")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cases, err := parseTestFile(body)
	if err != nil {
		return err
	}
	report := testReport{Passed: true, Cases: make([]testCaseReport, 0, len(cases))}
	testDir := filepath.Dir(path)
	for _, item := range cases {
		result := runTestCase(item, testDir)
		word := "passed"
		if !result.Passed {
			word = "failed"
			report.Passed = false
		}
		if _, err := fmt.Fprintf(stderr, "%s %s\n", item.Name, word); err != nil {
			return err
		}
		report.Cases = append(report.Cases, result)
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(report)
}

func parseTestFile(body []byte) ([]parsedCase, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var file struct {
		Cases []json.RawMessage `json:"cases"`
	}
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("test file is invalid: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("test file is invalid: extra value")
		}
		return nil, fmt.Errorf("test file is invalid: %w", err)
	}
	if len(file.Cases) == 0 {
		return nil, fmt.Errorf("test file is invalid: cases is empty")
	}
	cases := make([]parsedCase, 0, len(file.Cases))
	seen := map[string]struct{}{}
	for _, raw := range file.Cases {
		item, err := parseTestCase(raw)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[item.Name]; ok {
			return nil, fmt.Errorf("test file is invalid: duplicated case name %q", item.Name)
		}
		seen[item.Name] = struct{}{}
		cases = append(cases, item)
	}
	return cases, nil
}

func parseTestCase(raw json.RawMessage) (parsedCase, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var file testCaseFile
	if err := decoder.Decode(&file); err != nil {
		return parsedCase{}, fmt.Errorf("test file is invalid: %w", err)
	}
	if file.Name == "" {
		return parsedCase{}, fmt.Errorf("test file is invalid: case name is empty")
	}
	if file.File == "" {
		return parsedCase{}, fmt.Errorf("test file is invalid: case file is empty")
	}
	if _, ok := testStatuses[file.Expect.Status]; !ok {
		return parsedCase{}, fmt.Errorf("test file is invalid: invalid status %q", file.Expect.Status)
	}
	config, err := parseTestConfig(file.Config)
	if err != nil {
		return parsedCase{}, fmt.Errorf("test file is invalid: %w", err)
	}
	events := make([]parsedEvent, 0, len(file.Expect.Events))
	for _, rawEvent := range file.Expect.Events {
		event, err := parseTestEvent(rawEvent)
		if err != nil {
			return parsedCase{}, fmt.Errorf("test file is invalid: %w", err)
		}
		events = append(events, event)
	}
	return parsedCase{
		Name:   file.Name,
		File:   file.File,
		Config: config,
		Expect: parsedExpect{Status: file.Expect.Status, Events: events},
	}, nil
}

func parseTestConfig(raw json.RawMessage) (graph.Config, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return graph.Config{}, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var fields map[string]json.RawMessage
	if err := decoder.Decode(&fields); err != nil {
		return graph.Config{}, fmt.Errorf("config is invalid: %w", err)
	}
	if fields == nil {
		return graph.Config{}, fmt.Errorf("config must be an object")
	}
	for key, value := range fields {
		if _, ok := testConfigKeys[key]; !ok {
			return graph.Config{}, fmt.Errorf("unknown field %q", key)
		}
		if key == "slot" && !jsonObject(value) {
			return graph.Config{}, fmt.Errorf("slot must be an object")
		}
	}
	merged, err := json.Marshal(fields)
	if err != nil {
		return graph.Config{}, err
	}
	decoder = json.NewDecoder(bytes.NewReader(merged))
	decoder.DisallowUnknownFields()
	var parsed testConfig
	if err := decoder.Decode(&parsed); err != nil {
		return graph.Config{}, fmt.Errorf("config is invalid: %w", err)
	}
	out := graph.Config{
		Input: parsed.Input,
		Mails: parsed.Mails,
		Meta:  parsed.Meta,
		Slot:  parsed.Slot,
	}
	if parsed.ExecutionPolicy != nil {
		out.ExecutionPolicy = parsed.ExecutionPolicy
	}
	return out, nil
}

func parseTestEvent(raw json.RawMessage) (parsedEvent, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var file struct {
		Name string          `json:"name"`
		Data json.RawMessage `json:"data"`
		Meta json.RawMessage `json:"meta"`
	}
	if err := decoder.Decode(&file); err != nil {
		return parsedEvent{}, err
	}
	if file.Name == "" {
		return parsedEvent{}, fmt.Errorf("event name is empty")
	}
	event := parsedEvent{Name: file.Name}
	if len(bytes.TrimSpace(file.Data)) != 0 {
		value, err := decodeEventObject(file.Data)
		if err != nil {
			return parsedEvent{}, fmt.Errorf("event data must be an object")
		}
		event.Data = value
		event.HasData = true
	}
	if len(bytes.TrimSpace(file.Meta)) != 0 {
		value, err := decodeEventObject(file.Meta)
		if err != nil {
			return parsedEvent{}, fmt.Errorf("event meta must be an object")
		}
		event.Meta = value
		event.HasMeta = true
	}
	return event, nil
}

func decodeEventObject(raw json.RawMessage) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if _, ok := value.(map[string]any); !ok {
		return nil, fmt.Errorf("not an object")
	}
	return value, nil
}

func jsonObject(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '{'
}

func runTestCase(item parsedCase, testDir string) testCaseReport {
	report := testCaseReport{Name: item.Name, Passed: true}
	file := item.File
	if !filepath.IsAbs(file) {
		file = filepath.Join(testDir, file)
	}
	file, err := filepath.Abs(file)
	if err != nil {
		return testFileFailure(report, err)
	}
	body, err := os.ReadFile(file)
	if err != nil {
		return testFileFailure(report, err)
	}
	body, err = expandFileRefs(body, file)
	if err != nil {
		return testFileFailure(report, err)
	}
	body, component, err := componentRunBody(body)
	if err != nil {
		return testFileFailure(report, err)
	}
	compiled, err := ir.NewBuiltin().CompileJSON(body)
	if err != nil {
		if component {
			err = componentCompileError(err)
		}
		return testFileFailure(report, err)
	}
	if err := os.Chdir(filepath.Dir(file)); err != nil {
		return testFileFailure(report, err)
	}
	var events []graph.Event
	err = compiled.Launch(item.Config).Range(func(event graph.Event) {
		if component && componentShellEvent(event) {
			return
		}
		events = append(events, event)
	})
	if err != nil {
		return testFileFailure(report, err)
	}
	plain := make([]plainEvent, 0, len(events))
	for _, event := range events {
		converted, err := plainEventOf(event)
		if err != nil {
			return testFileFailure(report, err)
		}
		plain = append(plain, converted)
	}
	report.Failures = compareTest(item.Expect, plain)
	if len(report.Failures) > 0 {
		report.Passed = false
	}
	return report
}

func testFileFailure(report testCaseReport, err error) testCaseReport {
	report.Passed = false
	report.Failures = []testFailure{{Where: "file", Got: err.Error()}}
	return report
}

func plainEventOf(event graph.Event) (plainEvent, error) {
	body, err := json.Marshal(eventJSON{Name: event.Name, Data: event.Data, Meta: event.Meta})
	if err != nil {
		return plainEvent{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var out plainEvent
	if err := decoder.Decode(&out); err != nil {
		return plainEvent{}, err
	}
	return out, nil
}

func compareTest(expect parsedExpect, events []plainEvent) []testFailure {
	var failures []testFailure
	status, ok := eofStatus(events)
	if !ok || status != expect.Status {
		var got any
		if ok {
			got = status
		}
		failures = append(failures, testFailure{Where: "status", Want: expect.Status, Got: got})
	}
	for _, event := range expect.Events {
		failures = append(failures, matchTestEvent(event, events)...)
	}
	return failures
}

func eofStatus(events []plainEvent) (string, bool) {
	for _, event := range events {
		if event.Name != graph.EofEvent {
			continue
		}
		value, exists := event.Data["status"]
		status, isString := value.(string)
		if !exists || !isString {
			return "", false
		}
		return status, true
	}
	return "", false
}

func matchTestEvent(want parsedEvent, events []plainEvent) []testFailure {
	var same []plainEvent
	for _, event := range events {
		if event.Name == want.Name {
			same = append(same, event)
		}
	}
	leaves := testLeaves(want)
	if len(same) == 0 {
		return []testFailure{{Where: missingEventWhere(want.Name, leaves), Want: missingEventWant(want, leaves)}}
	}
	for _, event := range same {
		if testEventMatches(want, event) {
			return nil
		}
	}
	var failures []testFailure
	for _, leaf := range leaves {
		if testLeafMatches(leaf, same) {
			continue
		}
		var got any
		if len(same) == 1 {
			if value, ok := testValueAt(same[0], leaf.side, leaf.path); ok {
				got = value
			}
		}
		failures = append(failures, testFailure{Where: testLeafWhere(want.Name, leaf), Want: leaf.want, Got: got})
	}
	// 同名事件都在，只是没有任何一条同时带上全部字段。按字段报，不写成整条事件不存在。
	if len(failures) == 0 {
		for _, leaf := range leaves {
			var got any
			if len(same) == 1 {
				if value, ok := testValueAt(same[0], leaf.side, leaf.path); ok {
					got = value
				}
			}
			failures = append(failures, testFailure{Where: testLeafWhere(want.Name, leaf), Want: leaf.want, Got: got})
		}
	}
	if len(failures) == 0 {
		failures = append(failures, testFailure{Where: missingEventWhere(want.Name, leaves), Want: missingEventWant(want, leaves)})
	}
	return failures
}

func testEventMatches(want parsedEvent, got plainEvent) bool {
	if want.HasData && !testMatchValue(want.Data, got.Data) {
		return false
	}
	if want.HasMeta && !testMatchValue(want.Meta, got.Meta) {
		return false
	}
	return true
}

func testLeafMatches(leaf testLeaf, events []plainEvent) bool {
	for _, event := range events {
		value, ok := testValueAt(event, leaf.side, leaf.path)
		if ok && testMatchValue(leaf.want, value) {
			return true
		}
	}
	return false
}

func testLeaves(event parsedEvent) []testLeaf {
	var leaves []testLeaf
	if event.HasData {
		leaves = append(leaves, collectTestLeaves("data", event.Data, "")...)
	}
	if event.HasMeta {
		leaves = append(leaves, collectTestLeaves("meta", event.Meta, "")...)
	}
	return leaves
}

func collectTestLeaves(side string, value any, prefix string) []testLeaf {
	object, isObject := value.(map[string]any)
	if !isObject || len(object) == 0 {
		return []testLeaf{{side: side, path: prefix, want: value}}
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var leaves []testLeaf
	for _, key := range keys {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		leaves = append(leaves, collectTestLeaves(side, object[key], path)...)
	}
	return leaves
}

func testMatchValue(want, got any) bool {
	wantObject, wantIsObject := want.(map[string]any)
	if wantIsObject {
		gotObject, gotIsObject := got.(map[string]any)
		if !gotIsObject {
			return false
		}
		for key, wantValue := range wantObject {
			gotValue, ok := gotObject[key]
			if !ok || !testMatchValue(wantValue, gotValue) {
				return false
			}
		}
		return true
	}
	wantArray, wantIsArray := want.([]any)
	if wantIsArray {
		gotArray, gotIsArray := got.([]any)
		if !gotIsArray || len(wantArray) != len(gotArray) {
			return false
		}
		for i := range wantArray {
			if !testValuesEqual(wantArray[i], gotArray[i]) {
				return false
			}
		}
		return true
	}
	return testValuesEqual(want, got)
}

func testValuesEqual(a, b any) bool {
	if equal, ok := testNumbersEqual(a, b); ok {
		return equal
	}
	aObject, aIsObject := a.(map[string]any)
	bObject, bIsObject := b.(map[string]any)
	if aIsObject || bIsObject {
		if !aIsObject || !bIsObject || len(aObject) != len(bObject) {
			return false
		}
		for key, aValue := range aObject {
			bValue, exists := bObject[key]
			if !exists || !testValuesEqual(aValue, bValue) {
				return false
			}
		}
		return true
	}
	aArray, aIsArray := a.([]any)
	bArray, bIsArray := b.([]any)
	if aIsArray || bIsArray {
		if !aIsArray || !bIsArray || len(aArray) != len(bArray) {
			return false
		}
		for i := range aArray {
			if !testValuesEqual(aArray[i], bArray[i]) {
				return false
			}
		}
		return true
	}
	left, leftErr := json.Marshal(a)
	right, rightErr := json.Marshal(b)
	if leftErr != nil || rightErr != nil {
		return false
	}
	return bytes.Equal(left, right)
}

// JSON 数字按值相等。1、1.0 和 1e0 是同一个数。
func testNumbersEqual(a, b any) (bool, bool) {
	aNumber, aIsNumber := a.(json.Number)
	bNumber, bIsNumber := b.(json.Number)
	if !aIsNumber || !bIsNumber {
		return false, false
	}
	aRat, aOk := new(big.Rat).SetString(aNumber.String())
	bRat, bOk := new(big.Rat).SetString(bNumber.String())
	if !aOk || !bOk {
		return aNumber.String() == bNumber.String(), true
	}
	return aRat.Cmp(bRat) == 0, true
}

func testValueAt(event plainEvent, side, path string) (any, bool) {
	var current any
	if side == "meta" {
		current = event.Meta
	} else {
		current = event.Data
	}
	if path == "" {
		return current, current != nil
	}
	for _, part := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		next, ok := object[part]
		if !ok {
			return nil, false
		}
		current = next
	}
	return current, true
}

func testLeafWhere(name string, leaf testLeaf) string {
	where := "events." + name + "." + leaf.side
	if leaf.path != "" {
		where += "." + leaf.path
	}
	return where
}

func missingEventWhere(name string, leaves []testLeaf) string {
	where := "events." + name
	for _, leaf := range leaves {
		part := leaf.side
		if leaf.path != "" {
			part += "." + leaf.path
		}
		where += " " + part
	}
	return where
}

func missingEventWant(event parsedEvent, leaves []testLeaf) any {
	if len(leaves) == 0 {
		return nil
	}
	if len(leaves) == 1 {
		return leaves[0].want
	}
	out := map[string]any{}
	if event.HasData {
		out["data"] = event.Data
	}
	if event.HasMeta {
		out["meta"] = event.Meta
	}
	return out
}
