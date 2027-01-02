package cli

import "fmt"

type helpItem struct {
	label string
	zh    string
	en    string
}

func helpText(command, lang string) string {
	switch command {
	case "run":
		return formatHelp(lang, "sillo run <file> [--config <path>] [--no-persist [true|false]] [--thread-id <id>] [--checkpoint-id <id>] [--input <json>] [--mails <json>] [--resume-input <json>] [--resume-mails <json>] [--meta <json>] [--slot <json>] [--execution-policy <json>] [--checkpoint-policy <json>]", []helpItem{
			{"<file>", "一份图或组件。有 entry 是图。有 root 且没有 entry 是组件。", "A graph or a component file. An entry is a graph. A root without an entry is a component."},
			{"--config <path>", "这一次的 Launch 配置。不传时，图目录有 config.json 就用它，没有则是 {}。传了就按发出命令时的工作目录打开。", "Launch config for this run. When omitted, use config.json in the graph directory if it exists, otherwise {}. When passed, open it from the working directory where the command was issued."},
			{"--no-persist [true|false]", "这一次是否完全不持久化。不带值就是 true。不改 setting.json。", "Whether this run skips persistence. With no value, it is true. It does not change setting.json."},
			{"--thread-id <id>", "覆盖这一次的 threadId。没写就空着传给 Launch，不用图 id。", "Overrides threadId for this run. When omitted, Launch receives it empty. The graph id is not used."},
			{"--checkpoint-id <id>", "覆盖这一次的 checkpointId。没写就空着传入。", "Overrides checkpointId for this run. When omitted, it is passed empty."},
			{"--input <json>", "覆盖这一次的 input。", "Overrides input for this run."},
			{"--mails <json>", "覆盖这一次的 mails。", "Overrides mails for this run."},
			{"--resume-input <json>", "覆盖这一次的 resumeInput。", "Overrides resumeInput for this run."},
			{"--resume-mails <json>", "覆盖这一次的 resumeMails。", "Overrides resumeMails for this run."},
			{"--meta <json>", "覆盖这一次的 meta。", "Overrides meta for this run."},
			{"--slot <json>", "覆盖这一次的 slot。JSON 对象，原样放进 Launch 的 Slot。", "Overrides slot for this run. A JSON object passed through to Launch Slot."},
			{"--execution-policy <json>", "覆盖这一次的 executionPolicy。", "Overrides executionPolicy for this run."},
			{"--checkpoint-policy <json>", "覆盖这一次的 checkpointPolicy。", "Overrides checkpointPolicy for this run."},
		})
	case "post":
		return formatHelp(lang, "sillo post <graph> [--run <runId>] --target <target> --mails <json> [--run-id <runId>]", []helpItem{
			{"<graph>", "图文件。确定图目录，并看出当前有几个还活着的进程。", "Graph file. Selects the graph directory and which processes are live."},
			{"--run <runId>", "进程的 RunId，来自事件 meta 的 _run_id。不写时，只有一个活进程就用它，没有或多个就报错。", "Process RunId, from the event meta _run_id. When omitted, use the only live process. If there are none or several, the command fails."},
			{"--target <target>", "Post 的目标。", "Target passed to Post."},
			{"--mails <json>", "邮件的 JSON 数组。每个元素有 id、type、body。", "JSON array of mail. Each element has id, type, and body."},
			{"--run-id <runId>", "方法的 runId，选择进程内部的层。不写就是空字符串，表示这次 Launch 的这一层。", "The method's runId. It selects a layer inside the process. When omitted, the empty string means the layer of this Launch."},
		})
	case "frames":
		return formatHelp(lang, "sillo frames <graph> [--run <runId>] [--run-id <runId>]", []helpItem{
			{"<graph>", "图文件。确定图目录，并看出当前有几个还活着的进程。", "Graph file. Selects the graph directory and which processes are live."},
			{"--run <runId>", "进程的 RunId，来自事件 meta 的 _run_id。不写时，只有一个活进程就用它，没有或多个就报错。", "Process RunId, from the event meta _run_id. When omitted, use the only live process. If there are none or several, the command fails."},
			{"--run-id <runId>", "方法的 runId，选择进程内部的层。不写就是空字符串，表示这次 Launch 的这一层。", "The method's runId. It selects a layer inside the process. When omitted, the empty string means the layer of this Launch."},
		})
	case "cancel":
		return formatHelp(lang, "sillo cancel <graph> [--run <runId>]", []helpItem{
			{"<graph>", "图文件。确定图目录，并看出当前有几个还活着的进程。", "Graph file. Selects the graph directory and which processes are live."},
			{"--run <runId>", "进程的 RunId，来自事件 meta 的 _run_id。不写时，只有一个活进程就用它，没有或多个就报错。", "Process RunId, from the event meta _run_id. When omitted, use the only live process. If there are none or several, the command fails."},
		})
	case "suspend":
		return formatHelp(lang, "sillo suspend <graph> [--run <runId>]", []helpItem{
			{"<graph>", "图文件。确定图目录，并看出当前有几个还活着的进程。", "Graph file. Selects the graph directory and which processes are live."},
			{"--run <runId>", "进程的 RunId，来自事件 meta 的 _run_id。不写时，只有一个活进程就用它，没有或多个就报错。", "Process RunId, from the event meta _run_id. When omitted, use the only live process. If there are none or several, the command fails."},
		})
	case "live":
		return formatHelp(lang, "sillo live <graph>", []helpItem{
			{"<graph>", "图文件。确定图目录，列出其中还连得上的 RunId。", "Graph file. Selects the graph directory and lists the RunIds whose sockets still connect."},
		})
	case "draw":
		return formatHelp(lang, "sillo draw <graph>", []helpItem{
			{"<graph>", "图或组件文件。有 entry 就编译这张图；有 root 且没有 entry 就校验这份组件。在同目录写出 DOT；本机有 dot 时再写出 SVG。嵌在里面的组件和子图不展开。", "Graph or component file. entry compiles the graph. root without entry validates the component. Writes DOT beside it, and SVG when dot is installed. Nested components and subgraphs stay one node."},
		})
	case "builtins":
		return formatHelp(lang, "sillo builtins [id] [--lang zh|en]", []helpItem{
			{"[id]", "一条 builtin 的 id。不写就列出这些 id。", "A builtin id. When omitted, these ids are listed."},
			{"--lang zh|en", "这一次帮助和 builtins 的语言。不写就是英文，不看终端语言，也不写入 setting.json。", "Language for this help and for builtins. English when omitted. The terminal language is ignored, and setting.json is not changed."},
		})
	case "catalog":
		return formatHelp(lang, "sillo catalog [id]", []helpItem{
			{"[id]", "一条 builtin 的 id。不写就写出整份 catalog。", "A builtin id. When omitted, the whole catalog is written."},
		})
	case "update":
		return formatHelp(lang, "sillo update", []helpItem{
			{"sillo update", "用发布包替换当前的 sillo。先从 https://www.sillo.work/download 取，不通再从 GitHub 取。已经是这个版本时不替换。", "Replace the current sillo with a release archive. It tries https://www.sillo.work/download first, then GitHub. It does not replace the binary when that version is already installed."},
		})
	case "test":
		schemaLead := "The JSON Schema of the test file follows."
		exampleLead := "An example that can be edited follows."
		if lang == "zh" {
			schemaLead = "下面是这份测试文件的 JSON Schema。"
			exampleLead = "下面是一份可以改的例子。"
		}
		return formatHelp(lang, "sillo test <file>", []helpItem{
			{"<file>", "一份测试文件。里面的 cases 按顺序运行。", "A test file. Its cases run in order."},
		}) + schemaLead + "\n\n" + testSchema + "\n\n" + exampleLead + "\n\n" + testExample + "\n"
	default:
		return formatHelp(lang, "", []helpItem{
			{"sillo run", "按这一次的配置编译并启动一张 IR JSON 图或一份组件。", "Compile and start an IR JSON graph or a component file with this run's config."},
			{"sillo post", "向还活着的运行投递邮件。", "Deliver mail to a live run."},
			{"sillo frames", "查看还活着的运行的 frame。", "Show frames of a live run."},
			{"sillo cancel", "取消还活着的运行。原来的进程继续，直到运行结束。", "Cancel a live run. The original process continues until the run finishes."},
			{"sillo suspend", "暂停还活着的运行。原来的进程继续，直到运行结束。", "Suspend a live run. The original process continues until the run finishes."},
			{"sillo live", "列出这个图还活着的 RunId。", "List the RunIds that are still live for this graph."},
			{"sillo draw", "把一张 IR JSON 图或一份组件画成 DOT，本机有 dot 时再画成 SVG。", "Draw an IR JSON graph or a component as DOT, and as SVG when dot is installed."},
			{"sillo test", "按测试文件把每一次跑完，并报告过没过。", "Run each case in a test file and report whether it passed."},
			{"sillo builtins", "列出已注册的 actor、router 和 resource，也可以查看其中一条怎么用。", "List registered actors, routers, and resources, or show how to use one."},
			{"sillo catalog", "把这一版二进制里的内置 catalog 写成 JSON。可以只写一条。", "Write this binary's builtin catalog as JSON, or just one entry."},
			{"sillo update", "用发布包替换当前的 sillo。", "Replace the current sillo with a release archive."},
			{"--lang zh|en", "这一次帮助和 builtins 的语言。不写就是英文，不看终端语言，也不写入 setting.json。", "Language for this help and for builtins. English when omitted. The terminal language is ignored, and setting.json is not changed."},
		})
	}
}

func formatHelp(lang, usage string, items []helpItem) string {
	var text string
	if usage != "" {
		text = usage + "\n\n"
	}
	for _, item := range items {
		line := item.en
		if lang == "zh" {
			line = item.zh
		}
		text += fmt.Sprintf("%s\n  %s\n\n", item.label, line)
	}
	return text
}
