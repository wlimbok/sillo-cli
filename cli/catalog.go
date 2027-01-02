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

func executeBuiltins(args []string, lang string, stdout io.Writer) error {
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
		fmt.Fprint(stdout, builtinList(catalog, lang))
		return nil
	}
	text, ok := builtinDetail(catalog, name, lang)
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

func builtinList(catalog ir.Catalog, lang string) string {
	var b strings.Builder
	b.WriteString(textFor(lang, "下面是这一版里的 actor、router 和 resource。每条先写名字，再写标题。\n\n", "Actors, routers, and resources in this binary. Each entry is a name, then its title.\n\n"))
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
		writeText(&b, "    ", zhText(entry.def, "/title"), entry.def.Title, lang)
	}
	return b.String()
}

func builtinDetail(catalog ir.Catalog, name, lang string) (string, bool) {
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
		writeBuiltin(&b, entry, lang)
	}
	return b.String(), true
}

func writeBuiltin(b *strings.Builder, entry builtinEntry, lang string) {
	b.WriteString(entry.def.Id)
	b.WriteByte('\n')
	b.WriteString("  ")
	b.WriteString(entry.kind)
	b.WriteByte('\n')
	writeText(b, "  ", zhText(entry.def, "/title"), entry.def.Title, lang)
	b.WriteByte('\n')
	writeText(b, "  ", zhText(entry.def, "/description"), entry.def.Description, lang)
	b.WriteByte('\n')
	writeConfig(b, map[string]any(entry.def.ConfigSchema), entry.def.I18n, lang)
	b.WriteByte('\n')
	writeContract(b, entry.def, lang)
	if entry.kind == "router" {
		b.WriteByte('\n')
		writeBranches(b, entry.branches, entry.def.I18n, lang)
	}
}

func writeConfig(b *strings.Builder, schema map[string]any, i18n map[string]map[string]string, lang string) {
	props, _ := schema["properties"].(map[string]any)
	if len(props) == 0 {
		b.WriteString(textFor(lang, "没有要填的值\n", "Nothing to set.\n"))
		return
	}
	b.WriteString(textFor(lang, "配置\n\n", "Config\n\n"))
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
		writeFieldLines(b, "    ", required[name], prop, i18n, "/configSchema/properties/"+name+"/description", lang)
	}
}

func writeContract(b *strings.Builder, def ir.Definition, lang string) {
	b.WriteString(textFor(lang, "输入\n\n", "Input\n\n"))
	writeContractFields(b, def.Contract.Inputs, def.I18n, "/contract/inputs", "没有固定输入", "No fixed inputs.", lang)
	if def.Contract.AllowCustomInputs {
		b.WriteString(textFor(lang, "  节点可以在自己的 contract 里增加输入。\n", "  A node may add inputs in its own contract.\n"))
	} else {
		b.WriteString(textFor(lang, "  节点不能在自己的 contract 里增加输入。\n", "  A node may not add inputs in its own contract.\n"))
	}
	b.WriteString(textFor(lang, "\n输出\n\n", "\nOutput\n\n"))
	writeContractFields(b, def.Contract.Outputs, def.I18n, "/contract/outputs", "没有固定输出", "No fixed outputs.", lang)
	if def.Contract.AllowCustomOutputs {
		b.WriteString(textFor(lang, "  节点可以在自己的 contract 里增加输出。\n", "  A node may add outputs in its own contract.\n"))
	} else {
		b.WriteString(textFor(lang, "  节点不能在自己的 contract 里增加输出。\n", "  A node may not add outputs in its own contract.\n"))
	}
	b.WriteString(textFor(lang,
		"\n  增加或收窄的字段写在节点的 contract 上，不能删掉固定的必填字段，也不能自己把不允许增加改成允许。\n",
		"\n  Added or narrowed fields are written on the node's contract. Fixed required fields cannot be removed, and a node cannot grant itself permission to add fields.\n",
	))
	if len(def.Contract.TypeParams) == 0 {
		return
	}
	names := append([]string(nil), def.Contract.TypeParams...)
	sort.Strings(names)
	if lang == "zh" {
		fmt.Fprintf(b, "  类型参数 %s。节点只在 contract.typeArgs 里给这些参数绑定类型，不能另声明类型参数。\n", strings.Join(names, "、"))
		return
	}
	fmt.Fprintf(b, "  Type parameters %s. The node binds them only in contract.typeArgs and cannot declare new type parameters.\n", strings.Join(names, ", "))
}

func writeContractFields(b *strings.Builder, fields map[string]ir.FieldDefinition, i18n map[string]map[string]string, prefix, emptyZh, emptyEn, lang string) {
	if len(fields) == 0 {
		fmt.Fprintf(b, "  %s\n", textFor(lang, emptyZh, emptyEn))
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
		fmt.Fprintf(b, "    %s\n", textFor(lang, strings.Join(zh, "  "), strings.Join(en, "  ")))
		writeText(b, "    ", zhText(ir.Definition{I18n: i18n}, prefix+"/"+name+"/description"), field.Description, lang)
	}
}

func writeBranches(b *strings.Builder, schema map[string]any, i18n map[string]map[string]string, lang string) {
	props, _ := schema["properties"].(map[string]any)
	b.WriteString(textFor(lang, "路由\n\n", "Routes\n\n"))
	b.WriteString(textFor(lang, "每条路由要写这些字段。\n", "Each route has these fields.\n"))
	writeRouteField(b, "target", true, "string", "目标节点名。", "Target node name.", lang)
	writeRouteField(b, "payload", false, "", "省略或为空时沿用源节点的输出。", "Omitted or empty inherits the source output.", lang)
	writeRouteField(b, "as", false, "string", "这条路由结果的名字。", "Name of this route's result.", lang)
	writeRouteField(b, "await", false, "array", "要先完成的那些名字。", "Names that must finish first.", lang)
	b.WriteString(textFor(lang, "\n分支\n\n", "\nBranches\n\n"))
	b.WriteString(textFor(lang, "每条分支是一组路由。\n", "Each branch is a list of routes.\n"))
	for _, name := range sortedKeys(props) {
		prop, _ := props[name].(map[string]any)
		b.WriteByte('\n')
		b.WriteString("  ")
		b.WriteString(name)
		b.WriteByte('\n')
		desc, _ := prop["description"].(string)
		writeText(b, "    ", zhText(ir.Definition{I18n: i18n}, "/branchesSchema/properties/"+name+"/description"), desc, lang)
	}
}

func writeRouteField(b *strings.Builder, name string, required bool, typ, meaningZh, meaningEn, lang string) {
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
	fmt.Fprintf(b, "    %s\n", textFor(lang, strings.Join(zh, "  "), strings.Join(en, "  ")))
	writeText(b, "    ", meaningZh, meaningEn, lang)
}

func writeFieldLines(b *strings.Builder, indent string, required bool, prop map[string]any, i18n map[string]map[string]string, path, lang string) {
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
	fmt.Fprintf(b, "%s%s\n", indent, textFor(lang, strings.Join(zh, "  "), strings.Join(en, "  ")))
	if extra, ok := prop["additionalProperties"].(map[string]any); ok {
		valueZh, valueEn := valuePhrase(extra)
		fmt.Fprintf(b, "%s%s\n", indent, textFor(lang, "可以增加键，值是 "+valueZh+"。", "Extra keys are allowed. Each value is "+valueEn+"."))
	}
	desc, _ := prop["description"].(string)
	writeText(b, indent, zhText(ir.Definition{I18n: i18n}, path), desc, lang)
}

func writeText(b *strings.Builder, indent, zh, en, lang string) {
	writeLines(b, indent, textFor(lang, strings.TrimSpace(zh), strings.TrimSpace(en)))
}

func textFor(lang, zh, en string) string {
	if lang == "zh" {
		if zh != "" {
			return zh
		}
		return en
	}
	if en != "" {
		return en
	}
	return zh
}

func writeLines(b *strings.Builder, indent, text string) {
	if text == "" {
		return
	}
	for _, line := range strings.Split(text, "\n") {
		fmt.Fprintf(b, "%s%s\n", indent, line)
	}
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
