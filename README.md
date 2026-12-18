# ZeroTeX

> *English | [Tiếng Việt](./README.VN.md)*

> **Overleaf Simulator CLI** — Write LaTeX locally with **zero local TeX Live installation**, compile remotely via GitHub Actions (default: TinyTeX + Cache + SyncTeX, customizable via CI/CD), and automatically sync the output PDF & SyncTeX map locally (to disk `out/` by default, or optionally to RAM `/dev/shm`).

## Key Features

- **0 MB Local TeX Footprint:** All compilation runs on GitHub Actions using TinyTeX with caching (~20–30s per build).
- **Cross-Platform Single Binary:** Written in pure Go (standard library only), with no dependency on `gh` CLI or external runtimes.
- **Bidirectional SyncTeX:** Automatically rewrites runner paths inside `.synctex.gz` so `Ctrl+Click` in VS Code (LaTeX Workshop) jumps straight to the exact `.tex` line.
- **RAM-Backed Output (Optional):** Saves to `out/` on disk by default; pass `--ram` (or set `"ram": true`) to store outputs in `/dev/shm/zerotex_<project>` (Linux) or `%TEMP%\zerotex_<project>` (Windows) with a `ram_tmp` symlink.
- **Background Daemon or Synchronous Build:** Supports `zerotex poll -d` (PID-managed daemon) and `zerotex compile --wait`.

## Quickstart

```bash
# 1. Authenticate with GitHub
zerotex auth login --from-gh   # or: zerotex auth login --token <PAT>

# 2. Initialize a new project (GitHub repo + zerotex.json + CI/CD + .vscode)
zerotex init --name my-paper

# 3. Start background polling
zerotex poll -d

# 4. Edit .tex files and trigger remote compile
zerotex compile -m "update section 1"
```

## Full Documentation

See **[GUIDE.md](./GUIDE.md)** for complete setup instructions, `zerotex.json` configuration, SyncTeX usage, and troubleshooting (Vietnamese guide: [GUIDE.VN.md](./GUIDE.VN.md)).
