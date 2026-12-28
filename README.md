# sillo

[中文](README.zh-CN.md)

`sillo` runs a [Sillo](https://github.com/wlimbok/sillo) IR JSON graph from the command line. It does not add runtime behavior. The graph file's directory is the working directory, and it is where checkpoints, events, and the socket are stored.

Requires Go 1.25 or later.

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
```

`-h` and `--help` print the same text, in Chinese and then English.

`run` compiles the graph and starts it. Events are one JSON object per line on standard output. Without `--config`, it uses `<graph dir>/config.json` when that file exists, otherwise `{}`. A `--config` path is opened from the directory where you ran the command.

Checkpoints are written under `<graph dir>/checkpoints/`. Each launch has `<graph dir>/runs/<RunId>/`, with `config.json`, `events.jsonl`, and `socket` while the process is alive. Resume a suspended, idle, or failed run with:

```sh
sillo run <graph> --config runs/<RunId>/config.json
```

`post`, `frames`, `cancel`, and `suspend` talk to a live process. Leave out `--run` only when that graph has exactly one live run. `live` prints those RunIds, one per line.

`run` also reads `~/.sillo/setting.json` and `<graph dir>/.sillo/setting.json`. The local file overrides the same field. These files can set `checkpoint.limit`, `events.keep`, `events.drop`, `events.noPersist`, and `noPersist`. Unknown JSON fields are ignored.

A graph or component node may use `ref` to load another JSON file. The path is relative to the file that contains the `ref`.

## License

MIT. See [LICENSE](LICENSE).
