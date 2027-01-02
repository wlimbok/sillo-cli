package cli

import (
	"encoding/json"
	"testing"
)

func TestNumbersMatchByValue(t *testing.T) {
	one := json.Number("1")
	for _, spelling := range []string{"1.0", "1e0", "1.00"} {
		if !testValuesEqual(one, json.Number(spelling)) {
			t.Fatalf("%s did not match 1", spelling)
		}
	}
	if testValuesEqual(one, json.Number("2")) {
		t.Fatal("1 matched 2")
	}
	if !testValuesEqual([]any{json.Number("1.0")}, []any{json.Number("1")}) {
		t.Fatal("array number spelling did not match")
	}
}

func TestSplitEventReportsEachField(t *testing.T) {
	events := []plainEvent{
		{Name: "__TASKEND__", Data: map[string]any{"output": map[string]any{"value": json.Number("1")}}, Meta: map[string]any{"_executor": "one"}},
		{Name: "__TASKEND__", Data: map[string]any{"output": map[string]any{"value": json.Number("2")}}, Meta: map[string]any{"_executor": "two"}},
	}
	want := parsedEvent{
		Name:    "__TASKEND__",
		HasMeta: true,
		Meta:    map[string]any{"_executor": "one"},
		HasData: true,
		Data:    map[string]any{"output": map[string]any{"value": json.Number("2")}},
	}
	failures := matchTestEvent(want, events)
	if len(failures) != 2 {
		t.Fatalf("failures: %#v", failures)
	}
	wheres := map[string]testFailure{}
	for _, failure := range failures {
		wheres[failure.Where] = failure
		if failure.Got != nil {
			t.Fatalf("got %#v", failure)
		}
	}
	value, ok := wheres["events.__TASKEND__.data.output.value"]
	if !ok || value.Want != json.Number("2") {
		t.Fatalf("value failure: %#v", wheres)
	}
	executor, ok := wheres["events.__TASKEND__.meta._executor"]
	if !ok || executor.Want != "one" {
		t.Fatalf("executor failure: %#v", wheres)
	}
	for _, failure := range failures {
		if failure.Where == "events.__TASKEND__ data.output.value meta._executor" {
			t.Fatal("reported a missing event")
		}
	}
}
