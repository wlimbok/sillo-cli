# sillo-cli

[中文](README.zh-CN.md)

`sillo-cli` is the command-line tool for [Sillo](https://github.com/wlimbok/sillo). The command is `sillo`. It runs a Sillo IR JSON graph. It does not add runtime behavior. The graph file's directory is the working directory, and it is where checkpoints, events, and the socket are stored.

Requires no Go to install. Go 1.25 or later is only needed to build from source.

## Install

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/wlimbok/sillo-cli/main/install.sh | sh
```

This installs `sillo` into `/usr/local/bin` when that directory is writable, otherwise into `~/.local/bin`. It also creates `~/.sillo`. The script downloads from https://www.sillo.work/download first, and uses GitHub if that file is not a release archive.

Windows, in PowerShell:

```powershell
irm https://raw.githubusercontent.com/wlimbok/sillo-cli/main/install.ps1 | iex
```

This installs `sillo.exe` into `%USERPROFILE%\.local\bin` and creates `%USERPROFILE%\.sillo`. It chooses amd64 or arm64 from the machine. It downloads from https://www.sillo.work/download first, and uses GitHub if that file is not a release archive. Git Bash can run the shell script above; that script installs the Windows zip the same way.

## Build

```sh
go build -o sillo ./cmd/sillo
```

## Commands

```text
sillo run <graph> [--config <path>] [--no-persist [true|false]]
sillo post <graph> [--run <runId>] --target <target> --mails <json>
sillo frames <graph> [--run <runId>]
sillo cancel <graph> [--run <runId>]
sillo suspend <graph> [--run <runId>]
sillo live <graph>
sillo draw <graph>
sillo test <file>
sillo builtins [id] [--lang zh|en]
sillo catalog [id]
sillo update
```

`-h` and `--help` print the same text. Help, `builtins`, and `sillo test -h` are English unless `--lang zh` is set. `--lang en` is English. The terminal language is ignored, and the choice is not stored in `setting.json`. `catalog` still prints the full JSON, with Chinese in `i18n.zh-CN` and English in the field text.

`run` compiles the graph and starts it. Events are one JSON object per line on standard output. Without `--config`, it uses `<graph dir>/config.json` when that file exists, otherwise `{}`. A `--config` path is opened from the directory where you ran the command.

Checkpoints are written under `<graph dir>/checkpoints/`. Each launch has `<graph dir>/runs/<RunId>/`, with `config.json`, `events.jsonl`, and `socket` while the process is alive. Resume a suspended, idle, or failed run with:

```sh
sillo run <graph> --config runs/<RunId>/config.json
```

`post`, `frames`, `cancel`, and `suspend` talk to a live process. Leave out `--run` only when that graph has exactly one live run. `live` prints those RunIds, one per line.

`sillo draw` writes DOT beside the graph or component file, and SVG when `dot` is installed. `entry` compiles the graph. `root` without `entry` validates the component. A nested component or subgraph stays one node. It does not start a run.

`sillo test <file>` runs every case in a test file, in order. It does not read `config.json` or `setting.json`, it does not resume a run, and it does not post mail. It does not write `runs/`. Each case prints `<name> passed` or `<name> failed` on standard error. Standard output is one JSON report and a newline. `passed` is true only when every case passed. A case that failed still exits 0, and later cases still run. The exit code is the command itself: a written report exits 0. If the file cannot be opened, is not one JSON value, `cases` is empty, a `name` is empty or duplicated, a forbidden config field is set, or `slot` is not an object, the command fails, standard output is empty, and no case runs. With no file, standard error is `test file is required`.

`file` is a graph or a component. A relative path is relative to the test file, not the working directory. `config` is that case's Launch config. Omitted means `{}`. `threadId`, `checkpointId`, `resumeInput`, `resumeMails`, and `checkpointPolicy` are not allowed.

`expect.status` is required. It is the `__EOF__` `data.status`: `completed`, `failed`, `nodeFailed`, `suspended`, `idle`, or `canceled`. `expect.events` is optional. Each written event must match at least one actual event. Extra events do not fail the case. The name must match, and every written `data` and `meta` field must match. Omitted fields are not compared. Objects compare only the listed keys. Arrays must be equal as a whole. A name alone matches any event of that name, so extra events of that name do not fail the case. Same-name events are told apart by a written field such as `meta._executor`. Do not write `_run_id`, `_task_id`, or `_op_id`. They change on every run and are compared literally.

`sillo test -h` prints the usage, one sentence, the JSON Schema, and the example below. `--lang zh` changes the sentence only.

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

`sillo builtins` lists this binary's actors, routers, and resources by id, or shows how to use one id. Omit the id to list them. `sillo catalog` writes the builtin catalog as JSON, or just the entry for one id. Neither command reads `setting.json` or starts a run.

`sillo update` replaces this binary with the latest release. It tries https://www.sillo.work/download first, then GitHub. It does not replace the file when that version is already installed. `sillo -v` and `sillo --version` print the version. A source build prints `dev` and `sillo update` still installs the latest release. A release binary sets the version with `-X github.com/wlimbok/sillo-cli/cli.Version=<tag>`.

A graph or component node may use `ref` to load another JSON file. The path is relative to the file that contains the `ref`.

## Tool settings

`run` reads `~/.sillo/setting.json` and `<graph dir>/.sillo/setting.json`. These files configure the command, not the graph's Launch config. A missing file is an empty layer. The local file replaces the same field, and an omitted local field keeps the global value. Arrays are replaced as a whole, not joined. `checkpoint` and `events` merge by their own fields. Unknown fields are ignored. If a file cannot be opened, is not valid JSON, or gives a listed field the wrong type, `run` fails and does not start. `post`, `frames`, `cancel`, `suspend`, `live`, `draw`, `builtins`, `catalog`, `test`, and help do not read these files.

- `noPersist` is a boolean. Omitted or `false` writes checkpoints and `runs/<RunId>/config.json` and `events.jsonl`. `true` does not pass a file store, and does not write checkpoints, `config.json`, or `events.jsonl`. Events that remain still go to standard output. `runs/<RunId>/socket` stays open, so `post`, `frames`, `cancel`, `suspend`, and `live` can reach this run while it is alive. `checkpoint.limit` and `events.noPersist` do nothing in this mode. Existing `runs/` and `checkpoints/` are left in place. `--no-persist` overrides the merged value for this invocation only and does not change either file. No value means `true`. The next argument is the value only when it is the literal `true` or `false`.
- `checkpoint.limit` is a positive integer. For one `graphId` and `threadId`, only this many newest checkpoints are kept, in write order, and older ones are deleted. Omitted means no limit. Other graphs and other thread ids are not touched. The trim runs after each successful checkpoint write.
- `events.keep` is an array of event names. Only these names are written to standard output. Unless `events.noPersist` is `true`, only these names are appended to `events.jsonl`.
- `events.drop` is an array of event names. These names are not written to standard output. Unless `events.noPersist` is `true`, they are not appended to `events.jsonl`.
- `events.noPersist` is a boolean. Omitted or `false` appends the remaining events to `events.jsonl`. `true` does not append for this run. Bytes already in the file are not deleted or truncated. Standard output is unchanged.

When both `keep` and `drop` are set, the names in `keep` stay, then the names in `drop` are removed. When neither is set, every name stays. Filtering and `events.noPersist` do not stop checkpoint writes, and they do not stop updates to `runs/<RunId>/config.json`.

## License

MIT. See [LICENSE](LICENSE).
