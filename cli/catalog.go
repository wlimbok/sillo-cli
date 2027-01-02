package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"

	"github.com/wlimbok/sillo/ir"
)

func executeBuiltins(args []string, stdout io.Writer) error {
	var name string
	for _, arg := range args {
		if len(arg) >= 2 && arg[0] == '-' {
			return fmt.Errorf("unknown argument %s", arg)
		}
		if name != "" {
			return fmt.Errorf("unexpected argument %q", arg)
		}
		name = arg
	}
	catalog := ir.NewBuiltin().Catalog()
	if name == "" {
		fmt.Fprint(stdout, builtinList(catalog))
		return nil
	}
	text, ok := builtinDetail(catalog, name)
	if !ok {
		return fmt.Errorf("unknown builtin %q", name)
	}
	fmt.Fprint(stdout, text)
	return nil
}

func executeCatalog(args []string, stdout io.Writer) error {
	var name string
	for _, arg := range args {
		if len(arg) >= 2 && arg[0] == '-' {
			return fmt.Errorf("unknown argument %s", arg)
		}
		if name != "" {
			return fmt.Errorf("unexpected argument %q", arg)
		}
		name = arg
	}
	catalog := ir.NewBuiltin().Catalog()
	var body any = catalog
	if name != "" {
		matched := map[string]any{}
		if def, ok := catalog.Actors[name]; ok {
			matched["actors"] = map[string]ir.Definition{name: def}
		}
		if def, ok := catalog.Routers[name]; ok {
			matched["routers"] = map[string]ir.RouterDefinition{name: def}
		}
		if def, ok := catalog.Resources[name]; ok {
			matched["resources"] = map[string]ir.Definition{name: def}
		}
		if len(matched) == 0 {
			return fmt.Errorf("unknown builtin %q", name)
		}
		body = matched
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(body)
}

type builtinEntry struct {
	kind     string
	def      ir.Definition
	branches map[string]any
}

func builtinEntries(catalog ir.Catalog) []builtinEntry {
	var entries []builtinEntry
	for _, name := range sortedKeys(catalog.Actors) {
		entries = append(entries, builtinEntry{kind: "actor", def: catalog.Actors[name]})
	}
	for _, name := range sortedKeys(catalog.Routers) {
		router := catalog.Routers[name]
		entries = append(entries, builtinEntry{kind: "router", def: router.Definition, branches: map[string]any(router.BranchesSchema)})
	}
	for _, name := range sortedKeys(catalog.Resources) {
		entries = append(entries, builtinEntry{kind: "resource", def: catalog.Resources[name]})
	}
	return entries
}

func builtinList(catalog ir.Catalog) string {
	var b strings.Builder
	b.WriteString("下面是这一版里的 actor、router 和 resource。每条先写名字，再写中文标题和英文标题。\n")
	b.WriteString("Actors, routers, and resources in this binary. Each entry is a name, then its Chinese title and its English title.\n\n")
	last := ""
	for _, entry := range builtinEntries(catalog) {
		if entry.kind != last {
			if last != "" {
				b.WriteByte('\n')
			}
			b.WriteString(entry.kind)
			b.WriteString("\n\n")
			last = entry.kind
		} else {
			b.WriteByte('\n')
		}
		b.WriteString("  ")
		b.WriteString(entry.def.Id)
		b.WriteByte('\n')
		writeText(&b, "    ", zhText(entry.def, "/title"), entry.def.Title)
	}
	return b.String()
}

func builtinDetail(catalog ir.Catalog, name string) (string, bool) {
	var matched []builtinEntry
	for _, entry := range builtinEntries(catalog) {
		if entry.def.Id == name {
			matched = append(matched, entry)
		}
	}
	if len(matched) == 0 {
		return "", false
	}
	var b strings.Builder
	for i, entry := range matched {
		if i > 0 {
			b.WriteByte('\n')
		}
		writeBuiltin(&b, entry)
	}
	return b.String(), true
}

func writeBuiltin(b *strings.Builder, entry builtinEntry) {
	b.WriteString(entry.def.Id)
	b.WriteByte('\n')
	b.WriteString("  ")
	b.WriteString(entry.kind)
	b.WriteByte('\n')
	writeText(b, "  ", zhText(entry.def, "/title"), entry.def.Title)
	b.WriteByte('\n')
	writeText(b, "  ", zhText(entry.def, "/description"), entry.def.Description)
	b.WriteByte('\n')
	writeConfig(b, map[string]any(entry.def.ConfigSchema), entry.def.I18n)
	b.WriteByte('\n')
	writeContract(b, entry.def)
	if entry.kind == "router" {
		b.WriteByte('\n')
		writeBranches(b, entry.branches, entry.def.I18n)
	}
}

func writeConfig(b *strings.Builder, schema map[string]any, i18n map[string]map[string]string) {
	props, _ := schema["properties"].(map[string]any)
	if len(props) == 0 {
		b.WriteString("没有要填的值\nNothing to set.\n")
		return
	}
	b.WriteString("配置\n\n")
	required := stringSet(schema["required"])
	names := sortedKeys(props)
	for i, name := range names {
		if i > 0 {
			b.WriteByte('\n')
		}
		prop, _ := props[name].(map[string]any)
		b.WriteString("  ")
		b.WriteString(name)
		b.WriteByte('\n')
		writeFieldLines(b, "    ", required[name], prop, i18n, "/configSchema/properties/"+name+"/description")
	}
}

func writeContract(b *strings.Builder, def ir.Definition) {
	b.WriteString("输入\n\n")
	writeContractFields(b, def.Contract.Inputs, def.I18n, "/contract/inputs", "没有固定输入", "No fixed inputs.")
	if def.Contract.AllowCustomInputs {
		b.WriteString("  节点可以在自己的 contract 里增加输入。\n  A node may add inputs in its own contract.\n")
	} else {
		b.WriteString("  节点不能在自己的 contract 里增加输入。\n  A node may not add inputs in its own contract.\n")
	}
	b.WriteString("\n输出\n\n")
	writeContractFields(b, def.Contract.Outputs, def.I18n, "/contract/outputs", "没有固定输出", "No fixed outputs.")
	if def.Contract.AllowCustomOutputs {
		b.WriteString("  节点可以在自己的 contract 里增加输出。\n  A node may add outputs in its own contract.\n")
	} else {
		b.WriteString("  节点不能在自己的 contract 里增加输出。\n  A node may not add outputs in its own contract.\n")
	}
	b.WriteString("\n  增加或收窄的字段写在节点的 contract 上，不能删掉固定的必填字段，也不能自己把不允许增加改成允许。\n")
	b.WriteString("  Added or narrowed fields are written on the node's contract. Fixed required fields cannot be removed, and a node cannot grant itself permission to add fields.\n")
	if len(def.Contract.TypeParams) == 0 {
		return
	}
	names := append([]string(nil), def.Contract.TypeParams...)
	sort.Strings(names)
	joined := strings.Join(names, "、")
	fmt.Fprintf(b, "  类型参数 %s。节点只在 contract.typeArgs 里给这些参数绑定类型，不能另声明类型参数。\n", joined)
	fmt.Fprintf(b, "  Type parameters %s. The node binds them only in contract.typeArgs and cannot declare new type parameters.\n", strings.Join(names, ", "))
}

func writeContractFields(b *strings.Builder, fields map[string]ir.FieldDefinition, i18n map[string]map[string]string, prefix, emptyZh, emptyEn string) {
	if len(fields) == 0 {
		fmt.Fprintf(b, "  %s\n  %s\n", emptyZh, emptyEn)
		return
	}
	names := sortedKeys(fields)
	for i, name := range names {
		if i > 0 {
			b.WriteByte('\n')
		}
		field := fields[name]
		b.WriteString("  ")
		b.WriteString(name)
		b.WriteByte('\n')
		var zh, en []string
		if field.Required {
			zh, en = append(zh, "必填"), append(en, "Required")
		} else {
			zh, en = append(zh, "可省略"), append(en, "Optional")
		}
		if field.Type == "" {
			zh, en = append(zh, "JSON 值"), append(en, "JSON value")
		} else {
			zh, en = append(zh, field.Type), append(en, field.Type)
		}
		if field.Type == "array" && field.Element != nil && field.Element.Type != "" {
			zh = append(zh, "元素类型 "+field.Element.Type)
			en = append(en, "Element type "+field.Element.Type)
		}
		if field.Nullable {
			zh, en = append(zh, "可以为空"), append(en, "May be empty.")
		}
		fmt.Fprintf(b, "    %s\n    %s\n", strings.Join(zh, "  "), strings.Join(en, "  "))
		writeText(b, "    ", zhText(ir.Definition{I18n: i18n}, prefix+"/"+name+"/description"), field.Description)
	}
}

func writeBranches(b *strings.Builder, schema map[string]any, i18n map[string]map[string]string) {
	props, _ := schema["properties"].(map[string]any)
	b.WriteString("路由\n\n")
	b.WriteString("每条路由要写这些字段。\nEach route has these fields.\n")
	writeRouteField(b, "target", true, "string", "目标节点名。", "Target node name.")
	writeRouteField(b, "payload", false, "", "省略或为空时沿用源节点的输出。", "Omitted or empty inherits the source output.")
	writeRouteField(b, "as", false, "string", "这条路由结果的名字。", "Name of this route's result.")
	writeRouteField(b, "await", false, "array", "要先完成的那些名字。", "Names that must finish first.")
	b.WriteString("\n分支\n\n")
	b.WriteString("每条分支是一组路由。\nEach branch is a list of routes.\n")
	for _, name := range sortedKeys(props) {
		prop, _ := props[name].(map[string]any)
		b.WriteByte('\n')
		b.WriteString("  ")
		b.WriteString(name)
		b.WriteByte('\n')
		desc, _ := prop["description"].(string)
		writeText(b, "    ", zhText(ir.Definition{I18n: i18n}, "/branchesSchema/properties/"+name+"/description"), desc)
	}
}

func writeRouteField(b *strings.Builder, name string, required bool, typ, meaningZh, meaningEn string) {
	b.WriteString("  ")
	b.WriteString(name)
	b.WriteByte('\n')
	var zh, en []string
	if required {
		zh, en = append(zh, "必填"), append(en, "Required")
	} else {
		zh, en = append(zh, "可省略"), append(en, "Optional")
	}
	if typ == "" {
		zh, en = append(zh, "JSON 值"), append(en, "JSON value")
	} else {
		zh, en = append(zh, typ), append(en, typ)
	}
	if typ == "array" {
		zh, en = append(zh, "元素类型 string"), append(en, "Element type string")
	}
	fmt.Fprintf(b, "    %s\n    %s\n", strings.Join(zh, "  "), strings.Join(en, "  "))
	writeText(b, "    ", meaningZh, meaningEn)
}

func writeFieldLines(b *strings.Builder, indent string, required bool, prop map[string]any, i18n map[string]map[string]string, path string) {
	var zh, en []string
	if required {
		zh, en = append(zh, "必填"), append(en, "Required")
	} else {
		zh, en = append(zh, "可省略"), append(en, "Optional")
	}
	typ, _ := prop["type"].(string)
	if typ == "" {
		zh, en = append(zh, "JSON 值"), append(en, "JSON value")
	} else {
		zh, en = append(zh, typ), append(en, typ)
	}
	if typ == "array" {
		if items, ok := prop["items"].(map[string]any); ok {
			if et, _ := items["type"].(string); et != "" {
				zh = append(zh, "元素类型 "+et)
				en = append(en, "Element type "+et)
			}
		}
	}
	if n, ok := asInt(prop["minLength"]); ok && n == 1 {
		zh = append(zh, "不能为空")
		en = append(en, "Must not be empty.")
	}
	if values, ok := prop["enum"].([]any); ok && len(values) > 0 {
		zh = append(zh, "只能是 "+joinValues(values, "、")+"。")
		en = append(en, "Only "+joinValues(values, ", ")+".")
	}
	if value, ok := prop["default"]; ok {
		zh = append(zh, "没写时是 "+jsonValue(value))
		en = append(en, "When omitted, "+jsonValue(value))
	}
	fmt.Fprintf(b, "%s%s\n%s%s\n", indent, strings.Join(zh, "  "), indent, strings.Join(en, "  "))
	if extra, ok := prop["additionalProperties"].(map[string]any); ok {
		valueZh, valueEn := valuePhrase(extra)
		fmt.Fprintf(b, "%s可以增加键，值是 %s。\n%sExtra keys are allowed. Each value is %s.\n", indent, valueZh, indent, valueEn)
	}
	desc, _ := prop["description"].(string)
	writeText(b, indent, zhText(ir.Definition{I18n: i18n}, path), desc)
}

func writeText(b *strings.Builder, indent, zh, en string) {
	zh, en = separateLanguages(zh, en)
	if zh != "" && zh == en {
		en = ""
	}
	writeLines(b, indent, zh)
	if zh != "" && en != "" && (strings.Contains(zh, "\n") || strings.Contains(en, "\n")) {
		b.WriteByte('\n')
	}
	writeLines(b, indent, en)
}

func writeLines(b *strings.Builder, indent, text string) {
	if text == "" {
		return
	}
	for _, line := range strings.Split(text, "\n") {
		fmt.Fprintf(b, "%s%s\n", indent, line)
	}
}

func separateLanguages(zh, en string) (string, string) {
	zhParts := append(languageParts(zh, true), languageParts(en, true)...)
	enParts := append(languageParts(en, false), languageParts(zh, false)...)
	return joinParts(sinkCloser(uniqueParts(zhParts), "可配合")), joinParts(sinkCloser(uniqueParts(enParts), "Can be used with"))
}

func languageParts(text string, wantZh bool) []string {
	var parts []string
	for _, para := range strings.Split(text, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		var cur, known bool
		var buf []string
		flush := func() {
			if len(buf) == 0 {
				return
			}
			if cur == wantZh {
				parts = append(parts, strings.Join(buf, "\n"))
			}
			buf = nil
		}
		for _, line := range strings.Split(para, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			zhLine := hasHan(line)
			if !known {
				cur = zhLine
				known = true
			}
			if zhLine != cur {
				flush()
				cur = zhLine
			}
			buf = append(buf, line)
		}
		flush()
	}
	return parts
}

func uniqueParts(parts []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, part := range parts {
		if seen[part] {
			continue
		}
		seen[part] = true
		out = append(out, part)
	}
	return out
}

func sinkCloser(parts []string, prefix string) []string {
	var body, closers []string
	for _, part := range parts {
		if !strings.Contains(part, "\n") && strings.HasPrefix(part, prefix) {
			closers = append(closers, part)
		} else {
			body = append(body, part)
		}
	}
	return append(body, closers...)
}

func joinParts(parts []string) string {
	return strings.Join(parts, "\n\n")
}

func hasHan(text string) bool {
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func zhText(def ir.Definition, path string) string {
	if def.I18n == nil || def.I18n["zh-CN"] == nil {
		return ""
	}
	return def.I18n["zh-CN"][path]
}

func valuePhrase(schema map[string]any) (string, string) {
	typ, _ := schema["type"].(string)
	if typ == "array" {
		items, _ := schema["items"].(map[string]any)
		et, _ := items["type"].(string)
		if et == "" {
			return "JSON 值数组", "an array of JSON values"
		}
		return et + " 数组", "an array of " + et
	}
	if typ == "" {
		return "JSON 值", "a JSON value"
	}
	return typ, "a " + typ
}

func stringSet(value any) map[string]bool {
	set := map[string]bool{}
	items, _ := value.([]any)
	for _, item := range items {
		text, _ := item.(string)
		if text != "" {
			set[text] = true
		}
	}
	return set
}

func sortedKeys[T any](values map[string]T) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func asInt(value any) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, true
	case float64:
		return int(n), n == float64(int(n))
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	default:
		return 0, false
	}
}

func joinValues(values []any, sep string) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = jsonValue(value)
	}
	return strings.Join(parts, sep)
}

func jsonValue(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(raw)
}
