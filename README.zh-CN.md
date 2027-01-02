# sillo-cli

[English](README.md)

`sillo-cli` 是 [Sillo](https://github.com/wlimbok/sillo) 的命令行工具。命令名是 `sillo`。它运行一份 Sillo IR JSON 图，不另加运行时行为。图文件所在目录是这次运行的工作目录，检查点、事件和套接字都写在这里。

安装不需要 Go。只有从源码构建时才需要 Go 1.25 或更高版本。

## 安装

macOS 和 Linux：

```sh
curl -fsSL https://raw.githubusercontent.com/wlimbok/sillo-cli/main/install.sh | sh
```

`/usr/local/bin` 可写时，`sillo` 会装到那里，否则装到 `~/.local/bin`。同时会创建 `~/.sillo`。脚本先从 https://www.sillo.work/download 下载，不是发布包再从 GitHub 下载。

Windows 用 PowerShell：

```powershell
irm https://raw.githubusercontent.com/wlimbok/sillo-cli/main/install.ps1 | iex
```

`sillo.exe` 会装到 `%USERPROFILE%\.local\bin`，同时创建 `%USERPROFILE%\.sillo`。amd64 或 arm64 按这台机器选择。脚本先从 https://www.sillo.work/download 下载，不是发布包再从 GitHub 下载。Git Bash 也可以跑上面的 shell 脚本，它同样安装 Windows 的 zip。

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
sillo draw <图文件>
sillo test <file>
sillo builtins [id] [--lang zh|en]
sillo catalog [id]
sillo update
```

`-h` 和 `--help` 输出同一段文字。帮助、`builtins` 和 `sillo test -h` 不写 `--lang` 时是英文，`--lang zh` 是中文，`--lang en` 是英文。不看终端语言，也不写入 `setting.json`。`catalog` 仍输出整份 JSON，中文在 `i18n.zh-CN`，英文在各字段原文里。

`run` 编译并启动这张图。事件在标准输出上一行一个 JSON。不传 `--config` 时，图目录有 `config.json` 就用它，没有则是 `{}`。`--config` 的路径按发出命令时的工作目录打开。

检查点写在 `<图目录>/checkpoints/`。每一次启动有 `<图目录>/runs/<RunId>/`，里面是 `config.json`、`events.jsonl`，进程活着时还有 `socket`。暂停、idle 或失败后这样续跑：

```sh
sillo run <图文件> --config runs/<RunId>/config.json
```

`post`、`frames`、`cancel`、`suspend` 连到还活着的进程。只有这张图当前恰好一个活着的 Run 时，才可以不写 `--run`。`live` 把这些 RunId 逐行打出来。

`sillo draw` 在图或组件文件旁边写出 DOT。本机有 `dot` 时再写出 SVG。有 `entry` 就编译这张图。有 `root` 且没有 `entry` 就校验这份组件。嵌在里面的组件和子图仍是一个节点。它不启动运行。

`sillo test <file>` 按测试文件里的 cases 顺序，把每一次跑完。不读 `config.json` 和 `setting.json`，不续跑，也不投递邮件。不写 `runs/`。每一次在标准错误写 `<name> passed` 或 `<name> failed`。标准输出是一份 JSON 报告，末尾一个换行。只有全部通过时 `passed` 才是 true。某一次没过，退出码仍是 0，后面的 case 仍会跑。退出码表示这条命令本身：报告写出来就是 0。文件打不开、不是一个 JSON 值、`cases` 为空、`name` 为空或重复、写了禁止的配置字段，或 `slot` 不是对象时，命令失败，标准输出为空，一次都不跑。后面没有文件时，标准错误是 `test file is required`。

`file` 是一张图或一份组件。相对路径相对于测试文件，不相对于当前目录。`config` 是这一次的 Launch 配置，不写就是 `{}`。不能写 `threadId`、`checkpointId`、`resumeInput`、`resumeMails`、`checkpointPolicy`。

`expect.status` 必填，就是 `__EOF__` 的 `data.status`，只能是 `completed`、`failed`、`nodeFailed`、`suspended`、`idle`、`canceled`。`expect.events` 可以不写。写出的每一条事件都要有一条实际事件对上。多出来的事件不算失败。名字必须相同，写出的 `data` 和 `meta` 字段都相同，没写的不比。对象只比列出的键，数组整段相等。只写名字时，同名的任意一条都算对上，多出来的同名事件不算失败。同名事件靠写出的字段区分，例如 `meta._executor`。不要写 `_run_id`、`_task_id`、`_op_id`，它们每次都会变，按字面比较对不上。

`sillo test -h` 写出用法、一句说明、JSON Schema 和下面这份例子。`--lang zh` 只改那句说明。

```json
{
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
}
```

`sillo builtins` 按 id 列出这一版二进制里的 actor、router 和 resource，也可以查看其中一个 id 怎么用。不写 id 就列出这些 id。`sillo catalog` 把内置 catalog 写成 JSON，也可以只写一个 id。这两条都不读 `setting.json`，也不启动运行。

`sillo update` 用最新发布包替换当前这个二进制。先向 https://www.sillo.work/download 取，不通再向 GitHub 取。已经是这个版本时不替换。`sillo -v` 和 `sillo --version` 输出版本。源码构建打印 `dev`，这时 `sillo update` 仍会装上最新发布。发布的二进制用 `-X github.com/wlimbok/sillo-cli/cli.Version=<tag>` 写入版本。

graph 和 component 节点可以用 `ref` 引用另一份 JSON。相对路径相对于写出这个 `ref` 的那份文件。

## 工具行为

`run` 读取 `~/.sillo/setting.json` 和图目录下的 `.sillo/setting.json`。这两份配置的是命令自己的行为，不是这张图的 Launch 配置。文件不存在就当这一层是空的。本地写了的字段覆盖全局的同名字段，本地没写的字段沿用全局。数组整段替换，不把两边拼起来。`checkpoint` 和 `events` 按各自的字段合并。没列出的字段忽略。文件打不开、JSON 不合法，或列出的字段类型不对时，`run` 失败，不启动。`post`、`frames`、`cancel`、`suspend`、`live`、`draw`、`builtins`、`catalog`、`test` 和帮助不读这两份文件。

- `noPersist` 是布尔值。没写或为 `false` 时，写检查点，以及 `runs/<RunId>/` 里的 `config.json` 和 `events.jsonl`。为 `true` 时，不传文件存储，不写检查点，也不写 `config.json` 和 `events.jsonl`。留下的事件仍写到标准输出。`runs/<RunId>/socket` 仍然打开，运行期间 `post`、`frames`、`cancel`、`suspend`、`live` 照常找到这次运行。这时 `checkpoint.limit` 和 `events.noPersist` 不起作用。已经存在的 `runs/` 和 `checkpoints/` 不删。`--no-persist` 只覆盖这一次合并后的值，不改这两份文件。不带值就是 `true`。下一个参数只有字面 `true` 或 `false` 才当作它的值。
- `checkpoint.limit` 是正整数。同一个 `graphId` 加 `threadId` 只保留最近这么多份检查点，按写入顺序留下最新的，更早的删掉。没写就不限制。不动别的图和其他 `threadId`。每次成功写下检查点后按这个数裁。
- `events.keep` 是事件名数组。只有这些名字会写到标准输出。`events.noPersist` 不为 `true` 时，也只有这些名字追加到 `events.jsonl`。
- `events.drop` 是事件名数组。这些名字不写到标准输出。`events.noPersist` 不为 `true` 时，也不追加到 `events.jsonl`。
- `events.noPersist` 是布尔值。没写或为 `false` 时，把留下的事件追加到 `events.jsonl`。为 `true` 时，这一次不追加。文件里已有的内容不删、不截断。标准输出不受这一项影响。

`keep` 和 `drop` 都写了时，先留下 `keep` 里的名字，再去掉 `drop` 里的名字。两个都没写就全部留下。过滤和 `events.noPersist` 不阻止写检查点，也不阻止更新 `runs/<RunId>/config.json`。

## 许可证

MIT。见 [LICENSE](LICENSE)。
