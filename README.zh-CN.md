# sillo

[English](README.md)

`sillo` 用命令行运行 [Sillo](https://github.com/wlimbok/sillo) 的 IR JSON 图。它不另加运行时行为。图文件所在目录是这次运行的工作目录，检查点、事件和套接字都写在这里。

需要 Go 1.25 或更高版本。

## 构建

```sh
go build -o sillo ./cmd/sillo
```

## 命令

```text
sillo run <图文件> [--config <路径>] [--no-persist [true|false]]
sillo post <图文件> [--run <RunId>] --target <目标> --mails <json>
sillo frames <图文件> [--run <RunId>]
sillo cancel <图文件> [--run <RunId>]
sillo suspend <图文件> [--run <RunId>]
sillo live <图文件>
```

`-h` 和 `--help` 输出同一段文字，先中文，后英文。

`run` 编译并启动这张图。事件在标准输出上一行一个 JSON。不传 `--config` 时，图目录有 `config.json` 就用它，没有则是 `{}`。`--config` 的路径按发出命令时的工作目录打开。

检查点写在 `<图目录>/checkpoints/`。每一次启动有 `<图目录>/runs/<RunId>/`，里面是 `config.json`、`events.jsonl`，进程活着时还有 `socket`。暂停、idle 或失败后这样续跑：

```sh
sillo run <图文件> --config runs/<RunId>/config.json
```

`post`、`frames`、`cancel`、`suspend` 连到还活着的进程。只有这张图当前恰好一个活着的 Run 时，才可以不写 `--run`。`live` 把这些 RunId 逐行打出来。

`run` 还会读 `~/.sillo/setting.json` 和图目录下的 `.sillo/setting.json`。本地文件覆盖同名字段。可以配置 `checkpoint.limit`、`events.keep`、`events.drop`、`events.noPersist` 和 `noPersist`。JSON 里没列出的字段会被忽略。

graph 和 component 节点可以用 `ref` 引用另一份 JSON。相对路径相对于写出这个 `ref` 的那份文件。

## 许可证

MIT。见 [LICENSE](LICENSE)。
