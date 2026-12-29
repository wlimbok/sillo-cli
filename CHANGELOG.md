# Changelog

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
