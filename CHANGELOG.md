# Changelog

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
