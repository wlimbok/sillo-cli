package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuiltinListAndDetail(t *testing.T) {
	var out, errOut bytesBuffer
	if code := Main([]string{"builtins"}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	text := out.String()
	if !strings.Contains(text, "Actors, routers, and resources in this binary.") || !strings.Contains(text, "actor\n") || !strings.Contains(text, "  Pass\n    Pass\n") || strings.Contains(text, "透传") || strings.Contains(text, "原样返回全部输入") {
		t.Fatalf("list:\n%s", text)
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "--lang", "zh"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "下面是这一版里的 actor、router 和 resource。") || !strings.Contains(out.String(), "  Pass\n    透传\n") || strings.Contains(out.String(), "Actors, routers, and resources") {
		t.Fatalf("chinese list:\n%s", out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "AcquireMutex"}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	for _, want := range []string{"key", "Required", "string", "Must not be empty.", "frameLocal", "Optional", "No fixed inputs.", "A node may add inputs in its own contract."} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "必填") || strings.Contains(out.String(), "没有固定输入") {
		t.Fatalf("english detail has Chinese:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "  No fixed inputs.\n  A node may add inputs in its own contract.\n") {
		t.Fatalf("inputs are not indented\n%s", out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"--lang", "zh", "builtins", "AcquireMutex"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "必填") || !strings.Contains(out.String(), "没有固定输入") || strings.Contains(out.String(), "No fixed inputs.") || strings.Contains(out.String(), "Acquire mutex") {
		t.Fatalf("chinese detail:\n%s", out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "Pass"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "Nothing to set.") || strings.Contains(out.String(), "没有要填的值") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "Pass", "--lang", "zh"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "没有要填的值") || strings.Contains(out.String(), "Nothing to set.") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "BoolRouter"}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	if strings.Count(out.String(), "\n  target\n") != 1 {
		t.Fatalf("route fields were repeated\n%s", out.String())
	}
	for _, want := range []string{"value", "true", "false", "target", "payload", "as", "await", "Required", "boolean"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s\n%s", want, out.String())
		}
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "HTTPRequest"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "Extra keys are allowed. Each value is an array of string.") || strings.Contains(out.String(), "可以增加键，值是 string 数组。") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "MailFromObject"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "    graph mail\n") || strings.Contains(out.String(), "    graph mail\n    \n    graph.Mail\n") {
		t.Fatalf("english mail description:\n%s", out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "--lang", "zh", "MailFromObject"}, &out, &errOut); code != 0 || strings.Contains(out.String(), "graph mail") || !strings.Contains(out.String(), "    graph.Mail\n") {
		t.Fatalf("chinese mail description:\n%s", out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "ObjectFromMail"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "    graph mail\n") || strings.Contains(out.String(), "    graph mail\n    \n    graph.Mail\n") {
		t.Fatalf("english object description:\n%s", out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "--lang", "zh", "ObjectFromMail"}, &out, &errOut); code != 0 || strings.Contains(out.String(), "graph mail") || !strings.Contains(out.String(), "    graph.Mail\n") {
		t.Fatalf("chinese object description:\n%s", out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "Nope"}, &out, &errOut); code == 0 || out.String() != "" || !strings.Contains(errOut.String(), "unknown builtin") {
		t.Fatal(code, out.String(), errOut.String())
	}
	if code := Main([]string{"builtins", "Pass", "extra"}, &bytesBuffer{}, &bytesBuffer{}); code == 0 {
		t.Fatal("extra argument was accepted")
	}
}

func TestCatalogJSON(t *testing.T) {
	var out bytesBuffer
	if code := Main([]string{"catalog"}, &out, &bytesBuffer{}); code != 0 {
		t.Fatal(code)
	}
	var catalog map[string]any
	if err := json.Unmarshal([]byte(out.String()), &catalog); err != nil {
		t.Fatal(err)
	}
	actors, _ := catalog["actors"].(map[string]any)
	if _, ok := actors["Pass"]; !ok {
		t.Fatal("missing Pass")
	}
	pass, _ := actors["Pass"].(map[string]any)
	if title, _ := pass["title"].(string); title == "" || hasHan(title) {
		t.Fatal("catalog title is not English")
	}
	i18n, _ := pass["i18n"].(map[string]any)
	zh, _ := i18n["zh-CN"].(map[string]any)
	if len(zh) == 0 {
		t.Fatal("catalog dropped zh-CN")
	}
	routers, _ := catalog["routers"].(map[string]any)
	router, _ := routers["BoolRouter"].(map[string]any)
	branches, _ := router["branchesSchema"].(map[string]any)
	props, _ := branches["properties"].(map[string]any)
	if _, ok := props["true"]; !ok {
		t.Fatal("missing branch")
	}
	if _, ok := catalog["graphs"]; ok || catalog["components"] != nil {
		t.Fatal("catalog still has graphs or components")
	}
	out = bytesBuffer{}
	if code := Main([]string{"catalog", "AcquireMutex"}, &out, &bytesBuffer{}); code != 0 {
		t.Fatal(code)
	}
	var one map[string]any
	if err := json.Unmarshal([]byte(out.String()), &one); err != nil {
		t.Fatal(err)
	}
	oneActors, _ := one["actors"].(map[string]any)
	if _, ok := oneActors["AcquireMutex"]; !ok || len(oneActors) != 1 {
		t.Fatal(one)
	}
	if _, ok := one["graphs"]; ok || one["routers"] != nil || one["resources"] != nil {
		t.Fatal(one)
	}
	var empty bytesBuffer
	if code := Main([]string{"catalog", "Nope"}, &empty, &bytesBuffer{}); code == 0 || empty.String() != "" {
		t.Fatal(code, empty.String())
	}
	if code := Main([]string{"catalog", "--lang", "zh"}, &bytesBuffer{}, &bytesBuffer{}); code == 0 {
		t.Fatal("catalog accepted --lang")
	}
	if code := Main([]string{"catalog", "Pass", "extra"}, &bytesBuffer{}, &bytesBuffer{}); code == 0 {
		t.Fatal("catalog accepted two arguments")
	}
}

func TestBuiltinHelp(t *testing.T) {
	t.Setenv("LANG", "zh_CN.UTF-8")
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	var out, errOut bytesBuffer
	if code := Main([]string{"-h"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "List registered actors, routers, and resources, or show how to use one.") || !strings.Contains(out.String(), "Write this binary's builtin catalog as JSON, or just one entry.") || strings.Contains(out.String(), "列出已注册的 actor、router 和 resource") {
		t.Fatal(out.String())
	}
	english := out.String()
	out = bytesBuffer{}
	if code := Main([]string{"--lang", "en", "--help"}, &out, &bytesBuffer{}); code != 0 || out.String() != english {
		t.Fatal("explicit English help differed")
	}
	out = bytesBuffer{}
	if code := Main([]string{"-h", "--lang", "zh"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "列出已注册的 actor、router 和 resource，也可以查看其中一条怎么用。") || strings.Contains(out.String(), "List registered actors, routers, and resources, or show how to use one.") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "-h", "extra"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "When omitted, only the titles are listed.") || strings.Contains(out.String(), "不写就只列出标题。") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "-h", "--lang", "zh", "extra"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "不写就只列出标题。") || strings.Contains(out.String(), "When omitted, only the titles are listed.") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"catalog", "--help", "extra"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "When omitted, the whole catalog is written.") || strings.Contains(out.String(), "不写就写出整份 catalog。") {
		t.Fatal(out.String())
	}
	errOut = bytesBuffer{}
	if code := Main([]string{"-h", "--lang", "fr"}, &bytesBuffer{}, &errOut); code == 0 || !strings.Contains(errOut.String(), "invalid language") {
		t.Fatal(code, errOut.String())
	}
	errOut = bytesBuffer{}
	if code := Main([]string{"builtins", "--lang"}, &bytesBuffer{}, &errOut); code == 0 || !strings.Contains(errOut.String(), "missing value for --lang") {
		t.Fatal(code, errOut.String())
	}
	errOut = bytesBuffer{}
	if code := Main([]string{"run", "--lang", "zh", "missing.json"}, &bytesBuffer{}, &errOut); code == 0 || !strings.Contains(errOut.String(), "unknown argument --lang") {
		t.Fatal(code, errOut.String())
	}
	errOut = bytesBuffer{}
	if code := Main([]string{"-v", "--lang", "en"}, &bytesBuffer{}, &errOut); code == 0 || !strings.Contains(errOut.String(), "unknown argument --lang") {
		t.Fatal(code, errOut.String())
	}
}
