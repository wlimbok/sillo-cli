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
	if !strings.Contains(text, "下面是这一版里的 actor、router 和 resource。") || !strings.Contains(text, "actor\n") || !strings.Contains(text, "  Pass\n    透传\n    Pass\n") || strings.Contains(text, "原样返回全部输入") {
		t.Fatalf("list:\n%s", text)
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "AcquireMutex"}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	for _, want := range []string{"key", "必填", "string", "不能为空", "frameLocal", "可省略", "没有固定输入", "可以在自己的 contract 里增加输入"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s\n%s", want, out.String())
		}
	}
	if !strings.Contains(out.String(), "  没有固定输入\n  No fixed inputs.\n  节点可以在自己的 contract 里增加输入。\n") {
		t.Fatalf("inputs are not indented\n%s", out.String())
	}
	seenEnglish := false
	desc := out.String()[:strings.Index(out.String(), "\n配置")]
	for _, line := range strings.Split(desc, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "AcquireMutex" || line == "actor" || line == "获取 mutex" || line == "Acquire mutex" {
			continue
		}
		if hasHan(line) {
			if seenEnglish {
				t.Fatalf("mixed description:\n%s", desc)
			}
			continue
		}
		seenEnglish = true
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "Pass"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "没有要填的值") || !strings.Contains(out.String(), "Nothing to set.") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "BoolRouter"}, &out, &errOut); code != 0 {
		t.Fatal(errOut.String())
	}
	if strings.Count(out.String(), "\n  target\n") != 1 {
		t.Fatalf("route fields were repeated\n%s", out.String())
	}
	for _, want := range []string{"value", "true", "false", "target", "payload", "as", "await", "必填", "boolean"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s\n%s", want, out.String())
		}
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "HTTPRequest"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "可以增加键，值是 string 数组。") {
		t.Fatal(out.String())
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
	if code := Main([]string{"catalog", "Pass", "extra"}, &bytesBuffer{}, &bytesBuffer{}); code == 0 {
		t.Fatal("catalog accepted two arguments")
	}
}

func TestBuiltinHelp(t *testing.T) {
	var out bytesBuffer
	if code := Main([]string{"-h"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "列出已注册的 actor、router 和 resource，也可以查看其中一条怎么用。") || !strings.Contains(out.String(), "把这一版二进制里的内置 catalog 写成 JSON。可以只写一条。") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"builtins", "-h", "extra"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "不写就只列出标题。") {
		t.Fatal(out.String())
	}
	out = bytesBuffer{}
	if code := Main([]string{"catalog", "--help", "extra"}, &out, &bytesBuffer{}); code != 0 || !strings.Contains(out.String(), "不写就写出整份 catalog。") {
		t.Fatal(out.String())
	}
}
