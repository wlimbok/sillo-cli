package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wlimbok/sillo/ir"
)

func TestDrawDOTMarksNodesAndEdges(t *testing.T) {
	spec := &ir.Spec{
		Entry:     "start",
		Exit:      "side",
		AsyncBook: map[string][]string{"choose": {"worker"}},
		Nodes: []ir.NodeSpec{
			{Name: "start", Actor: &ir.ActorSpec{Id: "Pass"}, Options: &ir.NodeOptionsSpec{Next: []string{"choose"}}},
			{Name: "choose", Router: &ir.RouterSpec{Id: "BoolRouter", Branches: map[string][]ir.RouteSpec{
				"true":  {{Target: "worker", As: "job"}},
				"false": {{Target: "done", Await: []string{"job"}}},
			}}, Options: &ir.NodeOptionsSpec{Next: []string{"done"}, Keymaps: map[string]map[string]string{"side": {"a": "b"}, "done": {"a": "b"}}}},
			{Name: "worker", Actor: &ir.ActorSpec{Id: "Pass"}, Options: &ir.NodeOptionsSpec{Dock: true}},
			{Name: "side", Actor: &ir.ActorSpec{Id: "Pass"}},
			{Name: "lock", Actor: &ir.ActorSpec{Id: "AcquireMutex"}},
			{Name: "begin", Actor: &ir.ActorSpec{Id: "START"}},
			{Name: "sub", Graph: &ir.GraphSpec{Inline: &ir.Spec{Nodes: []ir.NodeSpec{{Name: "hidden-inner"}}}}},
			{Name: "box", Component: &ir.ComponentSpec{Id: "Piece", Inline: &ir.IslandSpec{Nodes: []ir.NodeSpec{{Name: "leaf"}}}}},
		},
	}
	dot := graphDOT(spec)
	for _, want := range []string{
		`nodesep=0.2`,
		`overlap=false`,
		`shape=diamond`,
		`fillcolor="#F8E7A0"`,
		`fillcolor="#EDE0F5"`,
		`color="#4B5563"`,
		`peripheries=2`,
		`shape=circle`,
		`label="START"`,
		`label="END"`,
		`fontcolor="#FFFFFF"`,
		`"__START__" -> "start"`,
		`"side" -> "__END__"`,
		`style=solid, color="#374151"`,
		`style=dashed, color="#2563EB"`,
		`style=dashed, color="#EA580C"`,
		`arrowhead=onormal`,
		`"box"`,
		`"sub"`,
	} {
		if !strings.Contains(dot, want) {
			t.Errorf("missing %s\n%s", want, dot)
		}
	}
	if strings.Contains(dot, "hidden-inner") || strings.Contains(dot, "leaf") {
		t.Fatalf("inner nodes were drawn:\n%s", dot)
	}
	if strings.Contains(dot, "legend_") {
		t.Fatalf("legend was written into the DOT file:\n%s", dot)
	}
	legend := legendDOT()
	for _, want := range []string{`入口`, `System`, `Subgraph`} {
		if !strings.Contains(legend, want) {
			t.Errorf("legend missing %s\n%s", want, legend)
		}
	}
	if strings.Count(dot, `"choose" -> "done"`) != 1 {
		t.Fatalf("router next or keymap was drawn:\n%s", dot)
	}
}

func TestDrawWritesDOTWithoutDot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	graph := filepath.Join(dir, "sample.json")
	os.WriteFile(graph, []byte(drawGraphJSON), 0o644)
	os.WriteFile(filepath.Join(dir, "setting.json"), []byte(`{`), 0o644)
	os.Mkdir(filepath.Join(dir, ".sillo"), 0o755)
	os.WriteFile(filepath.Join(dir, ".sillo", "setting.json"), []byte(`{`), 0o644)
	os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("stay"), 0o644)
	os.WriteFile(filepath.Join(dir, "sample.dot"), []byte("old"), 0o644)
	var out, err bytesBuffer
	if code := Main([]string{"draw", graph}, &out, &err); code != 0 {
		t.Fatal(code, err.String())
	}
	if !strings.Contains(out.String(), "已写出") || !strings.Contains(out.String(), "Wrote") || !strings.Contains(out.String(), "Graphviz") || !strings.Contains(out.String(), "dot -Tsvg") {
		t.Fatal(out.String())
	}
	if _, statErr := os.Stat(filepath.Join(dir, "sample.svg")); !os.IsNotExist(statErr) {
		t.Fatal("svg was written")
	}
	body, _ := os.ReadFile(filepath.Join(dir, "sample.dot"))
	if !strings.Contains(string(body), `"a"`) || string(body) == "old" {
		t.Fatalf("%s", body)
	}
	kept, _ := os.ReadFile(filepath.Join(dir, "keep.txt"))
	if string(kept) != "stay" {
		t.Fatal(string(kept))
	}
	if _, statErr := os.Stat(filepath.Join(dir, "runs")); !os.IsNotExist(statErr) {
		t.Fatal("runs was created")
	}
}

func TestDrawDotFailureLeavesDOT(t *testing.T) {
	dir := t.TempDir()
	writeFakeDot(t, dir, "#!/bin/sh\nout=\nprev=\nfor arg in \"$@\"; do\n  if [ \"$prev\" = \"-o\" ]; then out=$arg; fi\n  prev=$arg\ndone\necho junk > \"$out\"\nexit 1\n")
	t.Setenv("PATH", dir)
	graph := filepath.Join(dir, "sample.json")
	os.WriteFile(graph, []byte(drawGraphJSON), 0o644)
	var err bytesBuffer
	if code := Main([]string{"draw", graph}, &bytesBuffer{}, &err); code == 0 {
		t.Fatal("dot failure was ignored")
	}
	if _, statErr := os.Stat(filepath.Join(dir, "sample.dot")); statErr != nil {
		t.Fatal(statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "sample.svg")); !os.IsNotExist(statErr) {
		t.Fatal("failed svg was kept")
	}
}

func TestDrawDotSuccessWritesSVG(t *testing.T) {
	dir := t.TempDir()
	writeFakeDot(t, dir, "#!/bin/sh\nout=\nprev=\nfor arg in \"$@\"; do\n  if [ \"$prev\" = \"-o\" ]; then out=$arg; fi\n  prev=$arg\ndone\nprintf '%s\\n' '<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"10pt\" height=\"10pt\" viewBox=\"0 0 10 10\"></svg>' > \"$out\"\n")
	t.Setenv("PATH", dir)
	graph := filepath.Join(dir, "sample.json")
	os.WriteFile(graph, []byte(drawGraphJSON), 0o644)
	os.WriteFile(filepath.Join(dir, "sample.svg"), []byte("old"), 0o644)
	var out bytesBuffer
	if code := Main([]string{"draw", graph}, &out, &bytesBuffer{}); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "使用 dot 模式") || !strings.Contains(out.String(), "using dot mode") || !strings.Contains(out.String(), "-Kneato") {
		t.Fatal(out.String())
	}
	body, _ := os.ReadFile(filepath.Join(dir, "sample.svg"))
	if !strings.Contains(string(body), "<svg") || string(body) == "old" {
		t.Fatalf("%s", body)
	}
}

func TestDrawCompileFailureWritesNothing(t *testing.T) {
	dir := t.TempDir()
	graph := filepath.Join(dir, "bad.json")
	os.WriteFile(graph, []byte(`{"entry":"missing"}`), 0o644)
	if code := Main([]string{"draw", graph}, &bytesBuffer{}, &bytesBuffer{}); code == 0 {
		t.Fatal("invalid graph was drawn")
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.dot")); !os.IsNotExist(err) {
		t.Fatal("dot was written")
	}
	if _, err := os.Stat(filepath.Join(dir, "runs")); !os.IsNotExist(err) {
		t.Fatal("runs was created")
	}
}

func TestDrawHelp(t *testing.T) {
	var out bytesBuffer
	if code := Main([]string{"-h"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "把一张 IR JSON 图或一份组件画成 DOT，本机有 dot 时再画成 SVG。") || !strings.Contains(out.String(), "Draw an IR JSON graph or a component as DOT, and as SVG when dot is installed.") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"draw", "-h", "extra"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "sillo draw <graph>") {
		t.Fatal(code, out.String())
	}
}

func TestDrawComponentFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "piece.json")
	if err := os.WriteFile(path, []byte(drawComponentJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Main([]string{"draw", path}, &bytesBuffer{}, &bytesBuffer{}); code != 0 {
		t.Fatal(code)
	}
	dot, err := os.ReadFile(filepath.Join(dir, "piece.dot"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(dot)
	for _, want := range []string{`"gate"`, `"inner"`, `"sub"`, `fillcolor="#F8E7A0"`, `"gate" -> "inner"`, `"gate" -> "sub"`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s\n%s", want, text)
		}
	}
	for _, banned := range []string{"__START__", "__END__", "hidden-root", "hidden-leaf", `"s"`, `"t"`} {
		if strings.Contains(text, banned) {
			t.Fatalf("drew %s\n%s", banned, text)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "runs")); !os.IsNotExist(err) {
		t.Fatal("runs was created")
	}
	bad := filepath.Join(dir, "loose.json")
	if err := os.WriteFile(bad, []byte(`{"root":"gate","nodes":[{"name":"gate","actor":{"id":"Pass"}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var errOut bytesBuffer
	if code := Main([]string{"draw", bad}, &bytesBuffer{}, &errOut); code == 0 {
		t.Fatal("undocked root was drawn")
	}
	if strings.Contains(errOut.String(), "draw-piece") || !strings.Contains(errOut.String(), "component root must be dock") {
		t.Fatal(errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "loose.dot")); !os.IsNotExist(err) {
		t.Fatal("dot was written")
	}
	side := filepath.Join(dir, "side.json")
	if err := os.WriteFile(side, []byte(`{"root":"gate","nodes":[{"name":"gate","actor":{"id":"Pass"},"options":{"dock":true,"next":["leaf"]}},{"name":"leaf","actor":{"id":"Nope"}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	errOut = bytesBuffer{}
	if code := Main([]string{"draw", side}, &bytesBuffer{}, &errOut); code == 0 {
		t.Fatal("unknown actor was drawn")
	}
	if strings.Contains(errOut.String(), "draw-piece") || !strings.Contains(errOut.String(), "node leaf uses unknown actor: Nope") {
		t.Fatal(errOut.String())
	}
}

func writeFakeDot(t *testing.T, dir, script string) {
	t.Helper()
	path := filepath.Join(dir, "dot")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath(path); err != nil && !os.IsNotExist(err) && err != exec.ErrNotFound {
		t.Fatal(err)
	}
}

type bytesBuffer = struct {
	strings.Builder
}

const drawGraphJSON = `{
  "version": "v1",
  "id": "draw-sample",
  "entry": "a",
  "exit": "c",
  "contract": {"inputs": {}, "outputs": {}},
  "nodes": [
    {"name": "a", "actor": {"id": "Pass"}, "options": {"next": ["c"]}},
    {"name": "c", "actor": {"id": "Pass"}}
  ]
}
`

const drawComponentJSON = `{
  "root": "gate",
  "nodes": [
    {"name": "gate", "actor": {"id": "Pass"}, "options": {"dock": true, "next": ["inner", "sub"]}},
    {"name": "inner", "component": {"inline": {"root": "hidden-root", "nodes": [
      {"name": "hidden-root", "actor": {"id": "Pass"}, "options": {"dock": true, "next": ["hidden-leaf"]}},
      {"name": "hidden-leaf", "actor": {"id": "Pass"}}
    ]}}},
    {"name": "sub", "graph": {"inline": {
      "version": "v1",
      "id": "inner-graph",
      "entry": "s",
      "exit": "t",
      "contract": {"inputs": {}, "outputs": {}},
      "nodes": [
        {"name": "s", "actor": {"id": "Pass"}, "options": {"next": ["t"]}},
        {"name": "t", "actor": {"id": "Pass"}}
      ]
    }}}
  ]
}
`
