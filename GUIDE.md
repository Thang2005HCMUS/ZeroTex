# ZeroTeX User Guide (`GUIDE.md`)

> *English | [Tiếng Việt](./GUIDE.VN.md)*

This guide covers installation, configuration, and daily workflows for **ZeroTeX** — a CLI tool that simulates Overleaf using GitHub Actions as a remote LaTeX compiler.

---

## 1. Architecture

```text
[Local .tex] --(zerotex compile / git push)--> [GitHub Actions: TinyTeX + Cache]
                                                            |
                                                (outputs main.pdf + main.synctex.gz)
                                                            v
[VS Code LaTeX Workshop] <---(Bidirectional SyncTeX)--- [zerotex poll -> /dev/shm or %TEMP%]
```

1. You edit `.tex` files locally in your favorite editor.
2. `zerotex compile` runs `git add`, `commit`, and `push` to trigger the GitHub Actions workflow.
3. GitHub Actions compiles the document using **TinyTeX** (with `~/.TinyTeX` cached and automatic installation for missing `.sty` packages), producing `main.pdf` and `main.synctex.gz`.
4. `zerotex poll` monitors the workflow run, downloads and overwrites the artifacts in your temporary/RAM directory, and rewrites paths inside `main.synctex.gz` to match your local machine.

---

## 2. Prerequisites

- **`git`** installed and configured (SSH key or Git Credential Helper) to push to GitHub.
- A GitHub account.
- (Recommended) **VS Code** (or compatible IDE) with the **LaTeX Workshop** extension for PDF viewing and bidirectional SyncTeX.
- **No** local `texlive`, `miktex`, `latexmk`, or `gh` CLI installation required.

---

## 3. Building from Source

Requires Go >= 1.21:

```bash
cd zerotex

# Build for Linux
go build -o bin/zerotex .

# Cross-compile for Windows (64-bit)
GOOS=windows GOARCH=amd64 go build -o bin/zerotex.exe .
```

Add `zerotex` (or `zerotex.exe`) to your `PATH` to invoke it from any directory.

---

## 4. GitHub Authentication (`zerotex auth`)

ZeroTeX supports three authentication methods:

1. **Personal Access Token (PAT):**
   Create a GitHub Classic Token with `repo` and `workflow` scopes (or a Fine-grained Token with `Actions: Read/Write` and `Contents: Read/Write`), then run:
   ```bash
   zerotex auth login --token <YOUR_TOKEN>
   ```
2. **Import from `gh` CLI (if already logged in):**
   ```bash
   zerotex auth login --from-gh
   ```
3. **OAuth Device Flow (using your own GitHub OAuth App):**
   ```bash
   zerotex auth login --client-id <OAUTH_CLIENT_ID>
   ```

Verify authentication status:
```bash
zerotex auth status
```

**Credential storage locations:**
- **Linux:** `~/.config/zerotex/credentials.json`
- **Windows:** `C:\Users\<Username>\AppData\Roaming\zerotex\credentials.json`
- Or pass via environment variables `ZEROTEX_TOKEN` / `GITHUB_TOKEN`.

---

## 5. Project Initialization (`zerotex init`)

Inside a new or existing project directory:

```bash
zerotex init --name my-paper --src-dir src --branch main --private
```

Common flags:
- `--name`: Project and GitHub repository name (defaults to the current folder name).
- `--src-dir`: Directory containing LaTeX source files (defaults to `src`).
- `--branch`: Default Git branch (defaults to `main`).
- `--private`: Create a private GitHub repository (defaults to `true`; pass `--private=false` for public).
- `--no-remote`: Initialize locally without creating a GitHub repository.
- `--ram`: Store PDF/SyncTeX outputs in RAM (`/dev/shm` on Linux, `%TEMP%` on Windows) with a `ram_tmp` symlink instead of `out/` on disk.

`init` automatically generates:
- `zerotex.json`: Project configuration file.
- `.github/workflows/zerotex.yml`: CI/CD workflow (TinyTeX + Cache + SyncTeX).
- `.vscode/settings.json`: Pre-configured LaTeX Workshop settings.
- `.gitignore`: Ignores `.vscode/` and `ram_tmp`.
- `ram_tmp` symlink pointing to the RAM output directory (on Linux).
- Starter `src/main.tex` (if missing).

---

## 6. Configuration (`zerotex.json` & `zerotex config`)

Example `zerotex.json`:

```json
{
  "project_name": "my-paper",
  "repo": "username/my-paper",
  "branch": "main",
  "src_dir": "test-latex",
  "root_file": "main.tex",
  "workflow": ".github/workflows/zerotex.yml",
  "artifact": "zerotex-pdf",
  "out_dir": "out",
  "synctex": true,
  "interval_sec": 10
}
```

After editing `zerotex.json` (or providing a custom config file), apply the configuration to recreate `out_dir`, optional symlink, `.vscode/settings.json`, and the workflow file (existing custom `.yml` workflows are **preserved** and never overwritten):

```bash
zerotex config -f custom-config.json
```

**Storage modes (`out_dir` & `ram`):**
- **Default (Disk):** If `out_dir` is omitted and `ram` is `false`, outputs are saved to `out/` inside your project (automatically added to `.gitignore`), with no symlink created.
- **Optional RAM mode (`"ram": true` or `zerotex init --ram`):**
  - **Linux:** `/dev/shm/zerotex_<project_name>` (in-memory tmpfs) with a `ram_tmp` symlink.
  - **Windows:** `C:\Users\<Username>\AppData\Local\Temp\zerotex_<project_name>`.

*(Note: TinyTeX is only the default workflow template; you can point `"workflow"` and `"artifact"` in `zerotex.json` to any custom GitHub Actions workflow such as `xu-cheng/latex-action`, `tectonic`, `xelatex`, or `lualatex`.)*

*(Windows note: Creating symlinks without Administrator privileges or Developer Mode may fail on Windows. When symlink creation is unavailable, `zerotex` automatically points `latex-workshop.latex.outDir` in `.vscode/settings.json` directly to `%TEMP%\zerotex_<project_name>`.)*

---

## 7. Daily Workflow

### Option A: Background Polling + Separate Compile (Overleaf-style)
```bash
# Start background polling daemon (default interval: 10s)
zerotex poll -d

# Edit .tex files, then push to trigger remote compile
zerotex compile -m "update chapter 2"

# Check daemon status and latest GitHub Actions run
zerotex status

# Stop the background polling daemon when done
zerotex stop
```

### Option B: Foreground Polling
```bash
zerotex poll --interval 10
```
Press `Ctrl+C` to stop.

### Option C: Synchronous Compile (No Daemon)
```bash
zerotex compile -m "fix equation" --wait
```
Pushes changes, waits for GitHub Actions to finish, and downloads the updated PDF & SyncTeX before exiting.

### Inspecting Failed Build Logs
```bash
zerotex log
# Or inspect a specific run ID:
zerotex log --run 123456789 --tail 100
```

---

## 8. Bidirectional SyncTeX in VS Code

1. Install the **LaTeX Workshop** extension.
2. Open `main.tex` (or any chapter `.tex` file inside `src_dir`) and click **View LaTeX PDF**.
3. Navigate:
   - **PDF $\rightarrow$ Source:** `Ctrl+Click` anywhere on the PDF to jump to the corresponding `.tex` line.
   - **Source $\rightarrow$ PDF:** Place the cursor on a `.tex` line and press `Ctrl+Alt+J` to scroll the PDF to that location.

---

## 9. Troubleshooting

- **Missing `.sty` package errors:** The workflow parses `*.log`, looks up packages via `tlmgr search --global --file`, and auto-installs missing dependencies (up to 5 attempts). If a `babel` language option is missing (e.g., `Unknown option 'french'`), add `babel-french` to the `tlmgr install` list in `.github/workflows/zerotex.yml`.
- **PDF preview does not refresh automatically:** Some viewers cache the PDF when overwritten rapidly; click the Reload button in the PDF viewer toolbar or reopen the PDF tab.
- **`zerotex poll -d` reports already running after a crash:** Run `zerotex stop` to clean up the stale PID file, then start `zerotex poll -d` again.
