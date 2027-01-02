# Changelog

## 0.1.4 - 2027-01-03

- `sillo run` 可以启动一份组件。顶层有 `root` 且没有 `entry` 就是组件。壳上的开始和结束事件不写出，组件内子图带节点路径的开始和结束留下。编译错误不带壳节点的名字。
- `sillo test <file>` 按测试文件里的 cases 顺序运行。标准错误每行一个结果，标准输出一份 JSON。case 没过时退出码仍是 0。不读 `config.json` 和 `setting.json`，不写 `runs/`。JSON 数字按值比较。同名事件的字段不在同一条上时，按每个字段报告。

## 0.1.4 - 2027-01-03

- `sillo run` can start a component file. A root without an entry is a component. Shell start and end events are omitted. A subgraph's start and end stay when they carry a node path. Compile errors do not name the shell node.
- `sillo test <file>` runs the cases in a test file in order. Each result is one line on standard error, and standard output is one JSON report. A failed case still exits 0. It does not read `config.json` or `setting.json`, and it does not write `runs/`. JSON numbers match by value. Fields split across same-name events are reported per field.

## 0.1.3 - 2027-01-02

- 仓库和模块路径是 `github.com/wlimbok/sillo-cli`。依赖 sillo v0.1.6。
- graph 和 component 的 `ref` 只能单独出现。载入后，这个字段的值就是那份文件本身。
- `sillo draw` 把一张图或一份组件画成 DOT。本机有 `dot` 时再画成 SVG。没有类型的节点写成 `Custom`，没有 `id` 的子图写成 `Subgraph`，组件写成 `Component`。
- `sillo builtins` 列出这一版的 actor、router 和 resource，也可以查看其中一条怎么用。
- `sillo catalog` 把这一版二进制里的内置 catalog 写成 JSON。可以只写一条。
- 帮助和 `builtins` 一次只输出一种语言。不写 `--lang` 是英文，`--lang zh` 是中文，`--lang en` 是英文。不看终端语言，也不写入 `setting.json`。

## 0.1.3 - 2027-01-02

- The repository and module path are `github.com/wlimbok/sillo-cli`. It requires sillo v0.1.6.
- A graph or component `ref` must be the only field. After it loads, that field is the file itself.
- `sillo draw` draws a graph or a component as DOT, and as SVG when `dot` is installed. A node with no type is `Custom`, a subgraph with no `id` is `Subgraph`, and a component is `Component`.
- `sillo builtins` lists this version's actors, routers, and resources, or shows how to use one.
- `sillo catalog` writes this binary's builtin catalog as JSON, or just one entry.
- Help and `builtins` print one language. English is the default. `--lang zh` selects Chinese and `--lang en` selects English. The terminal language is ignored, and `setting.json` is not changed.

## 0.1.2 - 2026-12-29

- `sillo update` 用最新发布包替换当前二进制。先从 https://www.sillo.work/download 取，不通或不是发布包再从 GitHub 取。已经是这个版本时不替换。
- 安装脚本同样先从该地址取发布包。macOS 和 Linux 用 `install.sh`。Windows 用 `install.ps1`，Git Bash 用 `install.sh` 安装 zip。
- 校验清单里有别的文件但没有这个包，或校验和不符时，改向另一个地址取。清单是首页 HTML 或没有哈希行时，仍使用这个包。
- 解出来是空文件、符号链接或目录时，这个地址算失败。Windows 上已有的 `sillo.exe` 不能直接盖掉时，先改名再换上。
- `sillo -v` 和 `sillo --version` 输出版本。

## 0.1.2 - 2026-12-29

- `sillo update` replaces the current binary with the latest release. It tries https://www.sillo.work/download first, then GitHub. It does not replace the binary when that version is already installed.
- The install scripts use the same order. macOS and Linux use `install.sh`. Windows uses `install.ps1`, and Git Bash uses `install.sh` to install the zip.
- A checksum list that names other files but not this archive, or a mismatched checksum, tries the other address. An HTML page or a list with no hashes still accepts the archive.
- An empty file, a symlink, or a directory makes that address fail. On Windows, an existing `sillo.exe` that cannot be overwritten is renamed aside and then replaced.
- `sillo -v` and `sillo --version` print the version.

## 0.1.1 - 2026-12-29

- 使用 sillo v0.1.4 的文件检查点。正文在 `checkpoints/<checkpointId>`，每个线程一份名单。
- `checkpoint.limit` 删掉名单里已经没有、且套接字不在的 `runs/<RunId>/`。套接字还在时先留下，断开后再删。名单里又出现这个 `RunId` 时不删。
- 回写 `runs/<RunId>/config.json` 时保留原来的整数写法。
- `events.jsonl` 这一行没写完时不留下半行。
- 安装脚本会创建 `~/.sillo`。

## 0.1.1 - 2026-12-29

- Uses the sillo v0.1.4 file checkpoints. Bodies are `checkpoints/<checkpointId>`, and each thread has one list.
- `checkpoint.limit` deletes `runs/<RunId>/` when no list still names that run and its socket is down. A live socket is kept and deleted after it disconnects. A `RunId` that appears in a list again is not deleted.
- Rewriting `runs/<RunId>/config.json` keeps the original integer text.
- An `events.jsonl` line that was not fully written does not leave a partial line.
- The install script creates `~/.sillo`.

## 0.1.0 - 2026-12-28

首次公开发布。用发布的二进制安装 `sillo`，不需要本机安装 Go。
