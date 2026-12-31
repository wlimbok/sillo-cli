package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/wlimbok/sillo/ir"
)

func executeDraw(args []string, stdout, _ io.Writer) error {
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
	body, err := os.ReadFile(graphPath)
	if err != nil {
		return err
	}
	body, err = expandFileRefs(body, graphPath)
	if err != nil {
		return err
	}
	source, err := drawSource(body)
	if err != nil {
		return err
	}
	dir := filepath.Dir(graphPath)
	base := strings.TrimSuffix(filepath.Base(graphPath), filepath.Ext(graphPath))
	dotPath := filepath.Join(dir, base+".dot")
	if err := writeAtomic(dotPath, []byte(source), 0o644); err != nil {
		return err
	}
	svgPath := filepath.Join(dir, base+".svg")
	dot, err := exec.LookPath("dot")
	if err != nil {
		fmt.Fprintf(stdout, "已写出 %s。\nWrote %s.\n要得到 SVG，先安装 Graphviz，然后用这份 DOT 出图：dot -Tsvg -o %q %q。\nTo get an SVG, install Graphviz, then render this DOT: dot -Tsvg -o %q %q.\n这是 dot 模式。其他模式加上 -K，例如 dot -Kneato -Tsvg -o %q %q。\nThis is dot mode. Add -K for another mode, for example dot -Kneato -Tsvg -o %q %q.\n", dotPath, dotPath, svgPath, dotPath, svgPath, dotPath, svgPath, dotPath, svgPath, dotPath)
		return nil
	}
	if err := renderSVG(dot, source, svgPath); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "已写出 %s，使用 dot 模式。\nWrote %s, using dot mode.\n其他模式可以用这份 DOT 自己画，例如 dot -Kneato -Tsvg -o %q %q。\nDraw other modes from this DOT, for example dot -Kneato -Tsvg -o %q %q.\n", svgPath, svgPath, svgPath, dotPath, svgPath, dotPath)
	return nil
}

func renderSVG(dot, source, svgPath string) error {
	graph, err := runDot(dot, []byte(source))
	if err != nil {
		return err
	}
	body := graph
	if legend, err := runDot(dot, []byte(legendDOT())); err == nil {
		if composed, ok := composeSVG(string(legend), string(graph)); ok {
			body = []byte(composed)
		}
	}
	return writeAtomic(svgPath, body, 0o644)
}

func runDot(dot string, src []byte) ([]byte, error) {
	dir, err := os.MkdirTemp("", "sillo-draw-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "g.dot")
	out := filepath.Join(dir, "g.svg")
	if err := os.WriteFile(in, src, 0o644); err != nil {
		return nil, err
	}
	cmd := exec.Command(dot, "-Tsvg", "-o", out, in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return nil, fmt.Errorf("dot: %w", err)
		}
		return nil, fmt.Errorf("dot: %s", msg)
	}
	if err := pullLegendCaptions(out); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

func pullLegendCaptions(path string) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s := string(body)
	var b strings.Builder
	xAttr := regexp.MustCompile(`x="([0-9.]+)"`)
	for {
		i := strings.Index(s, "<title>legend_")
		if i < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:i])
		s = s[i:]
		end := strings.Index(s, "</g>")
		if end < 0 {
			b.WriteString(s)
			break
		}
		group := s[:end]
		titleEnd := strings.Index(group, "</title>")
		if titleEnd > 0 && strings.Contains(group[:titleEnd], "_t") {
			group = xAttr.ReplaceAllStringFunc(group, func(m string) string {
				v, err := strconv.ParseFloat(xAttr.FindStringSubmatch(m)[1], 64)
				if err != nil {
					return m
				}
				return fmt.Sprintf("x=\"%.2f\"", v-4)
			})
		}
		b.WriteString(group)
		s = s[end:]
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func composeSVG(legend, graph string) (string, bool) {
	lw, lh, lv, li, ok := splitSVG(legend)
	if !ok {
		return "", false
	}
	gw, gh, gv, gi, ok := splitSVG(graph)
	if !ok {
		return "", false
	}
	gap := 8.0
	w := lw
	if gw > w {
		w = gw
	}
	h := lh + gap + gh
	return fmt.Sprintf("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\"?>\n"+
		"<svg width=\"%.2fpt\" height=\"%.2fpt\" viewBox=\"0 0 %.2f %.2f\" xmlns=\"http://www.w3.org/2000/svg\" xmlns:xlink=\"http://www.w3.org/1999/xlink\">\n"+
		"<rect width=\"100%%\" height=\"100%%\" fill=\"#ffffff\"/>\n"+
		"<svg x=\"0\" y=\"0\" width=\"%.2f\" height=\"%.2f\" viewBox=\"%s\">%s</svg>\n"+
		"<svg x=\"0\" y=\"%.2f\" width=\"%.2f\" height=\"%.2f\" viewBox=\"%s\">%s</svg>\n"+
		"</svg>\n", w, h, w, h, lw, lh, lv, li, lh+gap, gw, gh, gv, gi), true
}

func splitSVG(s string) (w, h float64, view, inner string, ok bool) {
	i := strings.Index(s, "<svg")
	if i < 0 {
		return 0, 0, "", "", false
	}
	j := strings.Index(s[i:], ">")
	if j < 0 {
		return 0, 0, "", "", false
	}
	open := s[i : i+j]
	rest := s[i+j+1:]
	k := strings.LastIndex(rest, "</svg>")
	if k < 0 {
		return 0, 0, "", "", false
	}
	attr := func(name string) string {
		key := name + "=\""
		a := strings.Index(open, key)
		if a < 0 {
			return ""
		}
		a += len(key)
		b := strings.Index(open[a:], "\"")
		if b < 0 {
			return ""
		}
		return open[a : a+b]
	}
	width := strings.TrimSuffix(attr("width"), "pt")
	height := strings.TrimSuffix(attr("height"), "pt")
	view = attr("viewBox")
	if width == "" || height == "" || view == "" {
		return 0, 0, "", "", false
	}
	w, err := strconv.ParseFloat(width, 64)
	if err != nil {
		return 0, 0, "", "", false
	}
	h, err = strconv.ParseFloat(height, 64)
	if err != nil {
		return 0, 0, "", "", false
	}
	return w, h, view, rest[:k], true
}

func legendDOT() string {
	var b strings.Builder
	b.WriteString("digraph {\n")
	b.WriteString("  rankdir=LR;\n")
	b.WriteString("  bgcolor=\"#FFFFFF\";\n")
	b.WriteString("  nodesep=0.15;\n")
	b.WriteString("  ranksep=0.05;\n")
	writeLegend(&b)
	b.WriteString("}\n")
	return b.String()
}

func writeLegend(b *strings.Builder) {
	b.WriteString("  ")
	b.WriteString(dotID("legend_key"))
	b.WriteString(" [shape=none, margin=0, height=0.02, label=<\n")
	b.WriteString("<TABLE BORDER=\"0\" CELLBORDER=\"0\" CELLSPACING=\"0\" CELLPADDING=\"1\">\n<TR>\n")
	cell := func(fill, ink, zh, en string) {
		fmt.Fprintf(b, "<TD WIDTH=\"30\" HEIGHT=\"17\" BGCOLOR=\"%s\" ALIGN=\"CENTER\"><FONT COLOR=\"%s\" POINT-SIZE=\"8\">%s</FONT><BR/><FONT COLOR=\"%s\" POINT-SIZE=\"7\">%s</FONT></TD>\n", fill, ink, zh, ink, en)
	}
	cell("#F8E7A0", "#1F2937", "入口", "Dock")
	cell("#EDE0F5", "#1F2937", "锁", "Lock")
	cell("#EA580C", "#FFFFFF", "等待", "Await")
	cell("#2563EB", "#FFFFFF", "异步", "Async")
	b.WriteString("</TR>\n</TABLE>>];\n")
	icon := func(id, attrs string) {
		b.WriteString("  ")
		b.WriteString(dotID(id))
		b.WriteString(" [")
		b.WriteString(attrs)
		b.WriteString("];\n")
	}
	caption := func(id, zh, en string) {
		fmt.Fprintf(b, "  %s [shape=plaintext, width=0, height=0, margin=\"0,0\", label=<<FONT POINT-SIZE=\"8\">%s<BR/><FONT POINT-SIZE=\"7\">%s</FONT></FONT>>];\n", dotID(id), zh, en)
	}
	invis := func(from, to string) {
		gap := 2
		if strings.HasSuffix(to, "_t") {
			gap = 1
		}
		fmt.Fprintf(b, "  %s -> %s [style=invis, minlen=%d];\n", dotID(from), dotID(to), gap)
	}
	icon("legend_system", `shape=circle, fixedsize=true, width=0.24, height=0.24, style=filled, fillcolor="#111111", color="#111111", label=""`)
	caption("legend_system_t", "系统", "System")
	icon("legend_node", `shape=box, fixedsize=true, width=0.24, height=0.24, style=filled, fillcolor="#FFFFFF", color="#D0D5DD", penwidth=1.2, label=""`)
	caption("legend_node_t", "节点", "Node")
	icon("legend_router", `shape=diamond, fixedsize=true, width=0.24, height=0.24, style=filled, fillcolor="#F3F4F6", color="#D1D5DB", penwidth=1.2, label=""`)
	caption("legend_router_t", "路由", "Router")
	icon("legend_component", `shape=circle, fixedsize=true, width=0.24, height=0.24, style=filled, fillcolor="#FFFFFF", color="#111111", penwidth=1.6, label=""`)
	caption("legend_component_t", "组件", "Component")
	icon("legend_sub", `shape=box, fixedsize=true, width=0.13, height=0.13, style=filled, fillcolor="#FFFFFF", color="#4B5563", penwidth=1.2, peripheries=2, label=""`)
	caption("legend_sub_t", "子图", "Subgraph")
	line := func(id, style, color string, open bool) {
		icon(id+"a", `shape=none, width=0.01, height=0.01, label=""`)
		icon(id+"b", `shape=none, width=0.01, height=0.01, label=""`)
		fmt.Fprintf(b, "  %s -> %s [style=%s, color=%q, minlen=2, arrowsize=0.4", dotID(id+"a"), dotID(id+"b"), style, color)
		if open {
			b.WriteString(", arrowhead=onormal")
		}
		b.WriteString("];\n")
	}
	line("legend_next", "solid", "#374151", false)
	caption("legend_next_t", "后继", "Next")
	line("legend_branch", "dashed", "#374151", false)
	caption("legend_branch_t", "分支", "Branch")
	line("legend_keymap", "dotted", "#374151", true)
	caption("legend_keymap_t", "供数", "Keymap")
	order := []string{
		"legend_key",
		"legend_system", "legend_system_t",
		"legend_node", "legend_node_t",
		"legend_router", "legend_router_t",
		"legend_component", "legend_component_t",
		"legend_sub", "legend_sub_t",
		"legend_nexta",
		"legend_nextb", "legend_next_t",
		"legend_brancha",
		"legend_branchb", "legend_branch_t",
		"legend_keymapa",
		"legend_keymapb", "legend_keymap_t",
	}
	for i := 0; i < len(order)-1; i++ {
		from, to := order[i], order[i+1]
		if strings.HasSuffix(from, "a") && strings.HasSuffix(to, "b") {
			continue
		}
		invis(from, to)
	}
}

func drawSource(body []byte) (string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return "", err
	}
	// 只看这份 JSON 的顶层。有 entry 就是图；有 root 且没有 entry 才是组件。
	// Only this JSON's top level matters. entry means a graph. root without entry means a component.
	if _, ok := fields["root"]; ok {
		if _, graph := fields["entry"]; !graph {
			return componentSource(body)
		}
	}
	if _, err := ir.NewBuiltin().CompileJSON(body); err != nil {
		return "", err
	}
	var spec ir.Spec
	if err := json.Unmarshal(body, &spec); err != nil {
		return "", err
	}
	return graphDOT(&spec), nil
}

func componentSource(body []byte) (string, error) {
	var island ir.IslandSpec
	if err := json.Unmarshal(body, &island); err != nil {
		return "", err
	}
	if err := compileComponent(body); err != nil {
		return "", err
	}
	return componentDOT(&island), nil
}

func compileComponent(body []byte) error {
	wrapper := map[string]any{
		"version": "v1",
		"id":      "draw-component",
		"entry":   "draw-entry",
		"exit":    "draw-exit",
		"contract": map[string]any{
			"inputs":  map[string]any{},
			"outputs": map[string]any{},
		},
		"nodes": []any{
			map[string]any{
				"name":    "draw-entry",
				"actor":   map[string]any{"id": "Pass"},
				"options": map[string]any{"next": []any{"draw-exit"}},
			},
			map[string]any{"name": "draw-exit", "actor": map[string]any{"id": "Pass"}},
			map[string]any{"name": "draw-piece", "component": map[string]any{"inline": json.RawMessage(body)}},
		},
	}
	raw, err := json.Marshal(wrapper)
	if err != nil {
		return err
	}
	_, err = ir.NewBuiltin().CompileJSON(raw)
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, prefix := range []string{
		"invalid node draw-piece: invalid inline component: ",
		"invalid inline component draw-piece: ",
		"build component draw-piece: ",
	} {
		if strings.HasPrefix(msg, prefix) {
			return fmt.Errorf("%s", msg[len(prefix):])
		}
	}
	return err
}

func componentDOT(island *ir.IslandSpec) string {
	return pictureDOT(&ir.Spec{Nodes: island.Nodes, AsyncBook: island.AsyncBook}, false, island.Root)
}

func graphDOT(spec *ir.Spec) string {
	return pictureDOT(spec, true, "__START__")
}

func pictureDOT(spec *ir.Spec, terminals bool, anchor string) string {
	async := map[string]map[string]bool{}
	for source, targets := range spec.AsyncBook {
		set := map[string]bool{}
		for _, target := range targets {
			set[target] = true
		}
		async[source] = set
	}
	var b strings.Builder
	b.WriteString("digraph {\n")
	b.WriteString("  rankdir=LR;\n")
	b.WriteString("  bgcolor=\"#FFFFFF\";\n")
	b.WriteString("  nodesep=0.2;\n")
	b.WriteString("  ranksep=0.05;\n")
	b.WriteString("  pack=true;\n")
	b.WriteString("  packmode=\"array_u\";\n")
	b.WriteString("  overlap=false;\n")
	b.WriteString("  sep=\"+10\";\n")
	if terminals && spec.Entry != "" {
		writeTerminal(&b, "__START__", "START")
	}
	for _, node := range spec.Nodes {
		b.WriteString("  ")
		b.WriteString(dotID(node.Name))
		b.WriteString(" [")
		b.WriteString(nodeAttrs(node))
		b.WriteString("];\n")
	}
	if terminals && spec.Exit != "" {
		writeTerminal(&b, "__END__", "END")
	}
	if terminals && spec.Entry != "" {
		writeEdge(&b, "__START__", spec.Entry, "solid", "#374151", false)
	}
	for _, node := range spec.Nodes {
		next := map[string]bool{}
		if node.Options != nil {
			for _, target := range node.Options.Next {
				next[target] = true
				if node.Router != nil {
					continue
				}
				writeEdge(&b, node.Name, target, "solid", "#374151", false)
			}
		}
		if node.Router != nil {
			names := make([]string, 0, len(node.Router.Branches))
			for name := range node.Router.Branches {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				for _, route := range node.Router.Branches[name] {
					if route.Target == "" {
						continue
					}
					color := "#374151"
					if async[node.Name][route.Target] {
						color = "#2563EB"
					} else if len(route.Await) > 0 && route.As == "" {
						color = "#EA580C"
					}
					writeEdge(&b, node.Name, route.Target, "dashed", color, false)
				}
			}
		}
		if node.Options != nil {
			targets := make([]string, 0, len(node.Options.Keymaps))
			for target := range node.Options.Keymaps {
				targets = append(targets, target)
			}
			sort.Strings(targets)
			for _, target := range targets {
				if next[target] {
					continue
				}
				writeEdge(&b, node.Name, target, "dotted", "#374151", true)
			}
		}
	}
	if terminals && spec.Exit != "" {
		writeEdge(&b, spec.Exit, "__END__", "solid", "#374151", false)
	}
	for _, name := range strayRoots(spec, anchor, terminals) {
		fmt.Fprintf(&b, "  %s -> %s [style=invis, constraint=false];\n", dotID(anchor), dotID(name))
	}
	b.WriteString("}\n")
	return b.String()
}

func strayRoots(spec *ir.Spec, anchor string, terminals bool) []string {
	if anchor == "" || terminals && spec.Entry == "" {
		return nil
	}
	adj := map[string][]string{}
	link := func(a, b string) {
		if a == "" || b == "" {
			return
		}
		adj[a] = append(adj[a], b)
		adj[b] = append(adj[b], a)
	}
	if terminals {
		link("__START__", spec.Entry)
		if spec.Exit != "" {
			link(spec.Exit, "__END__")
		}
	}
	for _, node := range spec.Nodes {
		next := map[string]bool{}
		if node.Options != nil {
			for _, target := range node.Options.Next {
				next[target] = true
				if node.Router == nil {
					link(node.Name, target)
				}
			}
			for target := range node.Options.Keymaps {
				if !next[target] {
					link(node.Name, target)
				}
			}
		}
		if node.Router != nil {
			for _, routes := range node.Router.Branches {
				for _, route := range routes {
					link(node.Name, route.Target)
				}
			}
		}
	}
	seen := map[string]bool{}
	var walk func(string)
	walk = func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		for _, next := range adj[name] {
			walk(next)
		}
	}
	walk(anchor)
	var roots []string
	for _, node := range spec.Nodes {
		if seen[node.Name] {
			continue
		}
		roots = append(roots, node.Name)
		walk(node.Name)
	}
	return roots
}

func writeTerminal(b *strings.Builder, id, label string) {
	b.WriteString("  ")
	b.WriteString(dotID(id))
	fmt.Fprintf(b, " [shape=circle, style=filled, fillcolor=%q, color=%q, penwidth=1.2, fontcolor=%q, label=%s];\n", "#111111", "#111111", "#FFFFFF", dotID(label))
}

func writeEdge(b *strings.Builder, from, to, style, color string, open bool) {
	b.WriteString("  ")
	b.WriteString(dotID(from))
	b.WriteString(" -> ")
	b.WriteString(dotID(to))
	fmt.Fprintf(b, " [style=%s, color=%q, minlen=10", style, color)
	if open {
		b.WriteString(", arrowhead=onormal")
	}
	b.WriteString("];\n")
}

func nodeAttrs(node ir.NodeSpec) string {
	kind, fill, border, width, typeOnly := nodeStyle(node)
	if node.Options != nil && node.Options.Dock {
		fill = "#F8E7A0"
		border = "#E6C86A"
		if width < 2 {
			width = 2
		}
	}
	label := node.Name
	typeName := nodeType(node)
	if typeOnly {
		return fmt.Sprintf("shape=%s, style=filled, fillcolor=%q, color=%q, penwidth=%g, fontcolor=%q, label=%s", kind, fill, border, width, "#FFFFFF", dotID(typeName))
	}
	style := "rounded,filled"
	if kind == "circle" || kind == "diamond" {
		style = "filled"
	}
	extra := ""
	if node.Graph != nil {
		extra = ", peripheries=2"
	}
	return fmt.Sprintf("shape=%s, style=%q, fillcolor=%q, color=%q, penwidth=%g%s, label=<%s>", kind, style, fill, border, width, extra, htmlLabel(label, typeName))
}

func nodeStyle(node ir.NodeSpec) (shape, fill, border string, width float64, typeOnly bool) {
	shape, fill, border, width = "box", "#FFFFFF", "#D0D5DD", 1.2
	switch {
	case node.Actor != nil && (node.Actor.Id == "START" || node.Actor.Id == "END"):
		return "circle", "#111111", "#111111", 1.2, true
	case node.Component != nil:
		return "circle", "#FFFFFF", "#111111", 1.6, false
	case node.Router != nil:
		return "diamond", "#F3F4F6", "#D1D5DB", 1.2, false
	case node.Graph != nil:
		return "box", "#FFFFFF", "#4B5563", 1.2, false
	case node.Actor != nil && (node.Actor.Id == "AcquireMutex" || node.Actor.Id == "ReleaseMutex"):
		return "box", "#EDE0F5", "#CDB4E0", 1.2, false
	default:
		return shape, fill, border, width, false
	}
}

func nodeType(node ir.NodeSpec) string {
	switch {
	case node.Actor != nil && node.Actor.Id != "":
		return node.Actor.Id
	case node.Router != nil && node.Router.Id != "":
		return node.Router.Id
	case node.Graph != nil && node.Graph.Id != "":
		return node.Graph.Id
	case node.Component != nil && node.Component.Id != "":
		return node.Component.Id
	case node.Resource != nil && node.Resource.Id != "":
		return node.Resource.Id
	default:
		return "custom"
	}
}

func htmlLabel(name, typeName string) string {
	return "<FONT POINT-SIZE=\"11\" COLOR=\"#6B7280\">" + htmlText(name) + "</FONT><BR/><FONT POINT-SIZE=\"14\" COLOR=\"#1F2937\"><B>" + htmlText(typeName) + "</B></FONT>"
}

func htmlText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func dotID(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}
