package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"zerotex/internal/config"
	"zerotex/internal/github"
)

var Version = "dev"

func Run(args []string) int {
	if len(args) == 0 {
		PrintHelp()
		return 0
	}

	var err error
	switch args[0] {
	case "auth":
		err = cmdAuth(args[1:])
	case "init":
		err = cmdInit(args[1:])
	case "config":
		err = cmdConfig(args[1:])
	case "compile":
		err = cmdCompile(args[1:])
	case "poll":
		err = cmdPoll(args[1:])
	case "stop":
		err = cmdStop(args[1:])
	case "status":
		err = cmdStatus(args[1:])
	case "log":
		err = cmdLog(args[1:])
	case "version", "-v", "--version":
		fmt.Printf("zerotex %s\n", Version)
		return 0
	case "help", "-h", "--help":
		PrintHelp()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q\n\n", args[0])
		PrintHelp()
		return 1
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

func PrintHelp() {
	fmt.Print(`zerotex - Zero-local-TeX Overleaf simulator powered by GitHub Actions

Usage:
  zerotex <command> [options]

Commands:
  auth login    Authenticate with GitHub (token, --from-gh, or OAuth --client-id)
  auth status   Show current GitHub authentication status
  init          Initialize a local + GitHub LaTeX project with CI/CD & config
  config -f     Load a config JSON file, apply out_dir/ram_tmp/.vscode, and save
  compile       Commit & push changes to trigger GitHub Actions compile (--wait optional)
  poll          Poll GitHub Actions and overwrite PDF/SyncTeX in RAM (-d for daemon)
  stop          Stop the background 'zerotex poll -d' daemon
  status        Show daemon status and latest GitHub Actions run
  log           Show failed build logs from GitHub Actions
  version       Print zerotex version
`)
}

func cmdAuth(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: zerotex auth <login|status>")
	}
	switch args[0] {
	case "login":
		fs := flag.NewFlagSet("auth login", flag.ContinueOnError)
		token := fs.String("token", "", "GitHub Personal Access Token")
		fromGH := fs.Bool("from-gh", false, "Import token from existing 'gh auth token'")
		clientID := fs.String("client-id", "", "GitHub OAuth App Client ID for Device Flow")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}

		var tok string
		switch {
		case *token != "":
			tok = strings.TrimSpace(*token)
		case *fromGH:
			var err error
			tok, err = github.TokenFromGHCLI()
			if err != nil {
				return err
			}
		case *clientID != "":
			var err error
			tok, err = github.DeviceFlowLogin(*clientID)
			if err != nil {
				return err
			}
		default:
			fmt.Print("Paste GitHub Token (with repo & workflow scopes): ")
			reader := bufio.NewReader(os.Stdin)
			line, _ := reader.ReadString('\n')
			tok = strings.TrimSpace(line)
			if tok == "" {
				return errors.New("empty token")
			}
		}

		client := github.NewClient(tok)
		user, err := client.GetUser()
		if err != nil {
			return fmt.Errorf("verify token: %w", err)
		}
		if err := github.SaveToken(tok, user.Login); err != nil {
			return err
		}
		fmt.Printf("Authenticated as %s\n", user.Login)
		return nil

	case "status":
		creds, err := github.LoadToken()
		if err != nil {
			return err
		}
		user, err := github.NewClient(creds.Token).GetUser()
		if err != nil {
			return err
		}
		fmt.Printf("Logged in to GitHub as %s\n", user.Login)
		return nil

	default:
		return fmt.Errorf("unknown auth subcommand %q", args[0])
	}
}

func cmdInit(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	name := fs.String("name", filepath.Base(cwd), "Project / repository name")
	private := fs.Bool("private", true, "Create private GitHub repository")
	noRemote := fs.Bool("no-remote", false, "Skip creating GitHub repository")
	srcDir := fs.String("src-dir", "src", "LaTeX source directory")
	branch := fs.String("branch", "main", "Default Git branch")
	useRAM := fs.Bool("ram", false, "Store PDF/SyncTeX outputs in RAM (/dev/shm on Linux, %TEMP% on Windows) with ram_tmp symlink")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := ensureGitRepo(*branch); err != nil {
		return err
	}

	repoSlug := detectOriginRepo()
	if !*noRemote && repoSlug == "" {
		creds, err := github.LoadToken()
		if err != nil {
			return err
		}
		client := github.NewClient(creds.Token)
		repo, err := client.CreateRepo(*name, *private, "LaTeX project managed by zerotex")
		if err != nil {
			return fmt.Errorf("create GitHub repo: %w", err)
		}
		repoSlug = repo.FullName
		remoteURL := repo.SSHURL
		if remoteURL == "" {
			remoteURL = repo.CloneURL
		}
		if err := runGit("remote", "add", "origin", remoteURL); err != nil {
			_ = runGit("remote", "set-url", "origin", remoteURL)
		}
		fmt.Printf("Created GitHub repo: %s (%s)\n", repo.FullName, repo.HTMLURL)
	}

	cfg := config.DefaultConfig(*name, repoSlug, *branch, *useRAM)
	cfg.SrcDir = *srcDir
	if err := config.Save(config.DefaultConfigFile, cfg); err != nil {
		return err
	}
	if err := config.Apply(cfg); err != nil {
		return err
	}
	if err := writeWorkflowFile(cfg, false); err != nil {
		return err
	}
	if err := ensureStarterTex(cfg); err != nil {
		return err
	}

	fmt.Printf("Initialized zerotex project %q:\n", cfg.ProjectName)
	fmt.Printf("  config:   %s\n", config.DefaultConfigFile)
	fmt.Printf("  src_dir:  %s/%s\n", cfg.SrcDir, cfg.RootFile)
	fmt.Printf("  workflow: %s\n", cfg.Workflow)
	fmt.Printf("  out_dir:  %s (symlink: %s)\n", cfg.OutDir, cfg.SymlinkDir)
	return nil
}

func cmdConfig(args []string) error {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	filePath := fs.String("f", config.DefaultConfigFile, "Path to config JSON file")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*filePath)
	if err != nil {
		return err
	}
	if cfg.Repo == "" {
		cfg.Repo = detectOriginRepo()
	}
	if cfg.Branch == "" {
		cfg.Branch = currentGitBranch()
	}

	if err := config.Save(config.DefaultConfigFile, cfg); err != nil {
		return err
	}
	if err := config.Apply(cfg); err != nil {
		return err
	}
	if err := writeWorkflowFile(cfg, false); err != nil {
		return err
	}

	fmt.Printf("Applied config from %s -> %s\n", *filePath, config.DefaultConfigFile)
	fmt.Printf("  out_dir:  %s", cfg.OutDir)
	if cfg.SymlinkDir != "" {
		fmt.Printf(" (symlink: %s)", cfg.SymlinkDir)
	}
	fmt.Println()
	fmt.Printf("  workflow: %s\n", cfg.Workflow)
	return nil
}

func cmdCompile(args []string) error {
	fs := flag.NewFlagSet("compile", flag.ContinueOnError)
	msg := fs.String("m", fmt.Sprintf("compile: %s", time.Now().Format("2006-01-02 15:04:05")), "Commit message")
	wait := fs.Bool("wait", false, "Wait for GitHub Actions build and download PDF")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := loadWorkingConfig()
	if err != nil {
		return err
	}

	if err := runGit("add", "-A"); err != nil {
		return err
	}
	statusOut, err := gitOutput("status", "--porcelain")
	if err != nil {
		return err
	}
	if strings.TrimSpace(statusOut) != "" {
		if err := runGit("commit", "-m", *msg); err != nil {
			return err
		}
	} else {
		fmt.Println("No local changes to commit; pushing current HEAD...")
	}

	branch := cfg.Branch
	if branch == "" {
		branch = currentGitBranch()
	}
	var creds github.Credentials
	var owner, repo string
	var client *github.Client
	var prevRunID int64

	if *wait {
		creds, err = github.LoadToken()
		if err != nil {
			return err
		}
		owner, repo, err = cfg.OwnerRepo()
		if err != nil {
			return err
		}
		client = github.NewClient(creds.Token)
		if prevRuns, err := client.ListRuns(owner, repo, branch, cfg.Workflow, 1); err == nil && len(prevRuns) > 0 {
			prevRunID = prevRuns[0].ID
		}
	}

	if err := runGit("push", "-u", "origin", branch); err != nil {
		return err
	}
	fmt.Printf("Pushed to origin/%s. CI/CD compile triggered.\n", branch)

	if !*wait {
		return nil
	}

	headSHAOut, _ := gitOutput("rev-parse", "HEAD")
	headSHA := strings.TrimSpace(headSHAOut)

	fmt.Println("Waiting for workflow run to start...")
	var runID int64
	for i := 0; i < 15; i++ {
		runs, err := client.ListRuns(owner, repo, branch, cfg.Workflow, 5)
		if err == nil {
			for _, r := range runs {
				if r.ID == prevRunID {
					continue
				}
				if headSHA == "" || r.HeadSHA == headSHA {
					runID = r.ID
					break
				}
			}
			if runID != 0 {
				break
			}
		}
		time.Sleep(2 * time.Second)
	}
	if runID == 0 {
		return fmt.Errorf("no new workflow run triggered for commit %.7s (did changes match workflow paths?)", headSHA)
	}

	for {
		runs, err := client.ListRuns(owner, repo, branch, cfg.Workflow, 5)
		if err == nil {
			for _, r := range runs {
				if r.ID == runID && r.Status == "completed" {
					if r.Conclusion == "success" {
						files, err := client.DownloadArtifact(owner, repo, r.ID, cfg.Artifact, cfg.OutDir, cfg.SrcDir, cfg.SyncTeX)
						if err != nil {
							return err
						}
						for _, f := range files {
							fmt.Printf("Saved: %s\n", f)
						}
						return nil
					}
					logs, _ := client.GetFailedJobLogs(owner, repo, r.ID, 40)
					return fmt.Errorf("build #%d failed (%s):\n%s", r.ID, r.Conclusion, logs)
				}
			}
		}
		time.Sleep(time.Duration(cfg.IntervalSec) * time.Second)
	}
}

func cmdPoll(args []string) error {
	fs := flag.NewFlagSet("poll", flag.ContinueOnError)
	detach := fs.Bool("d", false, "Run polling in background daemon mode")
	interval := fs.Int("interval", 0, "Polling interval in seconds (overrides config)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := loadWorkingConfig()
	if err != nil {
		return err
	}
	if *interval > 0 {
		cfg.IntervalSec = *interval
	}
	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		return err
	}

	if *detach {
		return startDaemon(cfg)
	}

	creds, err := github.LoadToken()
	if err != nil {
		return err
	}
	owner, repo, err := cfg.OwnerRepo()
	if err != nil {
		return err
	}
	client := github.NewClient(creds.Token)

	fmt.Printf("Polling %s/%s (%s) every %ds -> %s (Ctrl+C to stop)\n",
		owner, repo, cfg.Branch, cfg.IntervalSec, cfg.OutDir)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	var lastDownloadedID int64
	var lastState string

	for {
		runs, err := client.ListRuns(owner, repo, cfg.Branch, cfg.Workflow, 1)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[%s] poll warning: %v\n", time.Now().Format("15:04:05"), err)
		} else if len(runs) > 0 {
			r := runs[0]
			state := fmt.Sprintf("%d:%s:%s", r.ID, r.Status, r.Conclusion)
			if state != lastState {
				now := time.Now().Format("15:04:05")
				if r.Status != "completed" {
					fmt.Printf("[%s] Compiling #%d (%s) [%s]...\n", now, r.ID, r.DisplayTitle, r.Status)
				} else if r.Conclusion == "success" && r.ID != lastDownloadedID {
					fmt.Printf("[%s] Build #%d succeeded! Downloading...\n", now, r.ID)
					files, err := client.DownloadArtifact(owner, repo, r.ID, cfg.Artifact, cfg.OutDir, cfg.SrcDir, cfg.SyncTeX)
					if err != nil {
						fmt.Fprintf(os.Stderr, "[%s] download error: %v\n", now, err)
					} else {
						for _, f := range files {
							info, _ := os.Stat(f)
							var kb float64
							if info != nil {
								kb = float64(info.Size()) / 1024
							}
							fmt.Printf("  -> Overwritten: %s (%.1f KB)\n", f, kb)
						}
						lastDownloadedID = r.ID
					}
				} else if r.Conclusion != "success" {
					fmt.Printf("[%s] Build #%d failed (%s): %s\n", now, r.ID, r.Conclusion, r.HTMLURL)
				}
				lastState = state
			}
		}

		select {
		case <-sigCh:
			fmt.Println("\nStopped polling.")
			return nil
		case <-time.After(time.Duration(cfg.IntervalSec) * time.Second):
		}
	}
}

func startDaemon(cfg config.Config) error {
	pidPath := cfg.PIDFile()
	if raw, err := os.ReadFile(pidPath); err == nil {
		if oldPID, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && isProcessAlive(oldPID) {
			return fmt.Errorf("poll daemon already running (PID %d); run 'zerotex stop' first", oldPID)
		}
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	logFile, err := os.OpenFile(cfg.LogFile(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}

	cmd := exec.Command(exe, "poll", "--interval", strconv.Itoa(cfg.IntervalSec))
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	logFile.Close()

	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("Started zerotex poll daemon (PID %d)\n  pid: %s\n  log: %s\n", pid, pidPath, cfg.LogFile())
	return nil
}

func cmdStop(args []string) error {
	cfg, err := loadWorkingConfig()
	if err != nil {
		return err
	}
	pidPath := cfg.PIDFile()
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		return fmt.Errorf("no PID file at %s (daemon not running?)", pidPath)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		_ = os.Remove(pidPath)
		return fmt.Errorf("invalid PID in %s", pidPath)
	}
	proc, err := os.FindProcess(pid)
	if err == nil {
		_ = proc.Signal(syscall.SIGTERM)
		time.Sleep(300 * time.Millisecond)
		if isProcessAlive(pid) {
			_ = proc.Kill()
		}
	}
	_ = os.Remove(pidPath)
	fmt.Printf("Stopped zerotex poll daemon (PID %d)\n", pid)
	return nil
}

func cmdStatus(args []string) error {
	cfg, err := loadWorkingConfig()
	if err != nil {
		return err
	}
	if raw, err := os.ReadFile(cfg.PIDFile()); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && isProcessAlive(pid) {
			fmt.Printf("Daemon: running (PID %d)\n", pid)
		} else {
			fmt.Println("Daemon: stopped (stale PID file)")
		}
	} else {
		fmt.Println("Daemon: stopped")
	}

	creds, err := github.LoadToken()
	if err != nil {
		return nil
	}
	owner, repo, err := cfg.OwnerRepo()
	if err != nil {
		return nil
	}
	runs, err := github.NewClient(creds.Token).ListRuns(owner, repo, cfg.Branch, cfg.Workflow, 1)
	if err != nil {
		return err
	}
	if len(runs) > 0 {
		r := runs[0]
		fmt.Printf("Latest run: #%d [%s/%s] %q (%s)\n", r.ID, r.Status, r.Conclusion, r.DisplayTitle, r.HTMLURL)
	}
	return nil
}

func cmdLog(args []string) error {
	fs := flag.NewFlagSet("log", flag.ContinueOnError)
	runID := fs.Int64("run", 0, "Specific run ID (defaults to latest failed run)")
	tail := fs.Int("tail", 60, "Number of trailing log lines")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := loadWorkingConfig()
	if err != nil {
		return err
	}
	creds, err := github.LoadToken()
	if err != nil {
		return err
	}
	owner, repo, err := cfg.OwnerRepo()
	if err != nil {
		return err
	}
	client := github.NewClient(creds.Token)

	targetID := *runID
	if targetID == 0 {
		runs, err := client.ListRuns(owner, repo, cfg.Branch, cfg.Workflow, 10)
		if err != nil {
			return err
		}
		for _, r := range runs {
			if r.Conclusion == "failure" {
				targetID = r.ID
				break
			}
		}
		if targetID == 0 && len(runs) > 0 {
			targetID = runs[0].ID
		}
	}
	if targetID == 0 {
		return errors.New("no workflow runs found")
	}

	logs, err := client.GetFailedJobLogs(owner, repo, targetID, *tail)
	if err != nil {
		return err
	}
	fmt.Printf("=== Run #%d Logs ===\n%s\n", targetID, logs)
	return nil
}

func loadWorkingConfig() (config.Config, error) {
	cfg, err := config.Load(config.DefaultConfigFile)
	if err != nil {
		return config.Config{}, fmt.Errorf("%w (run 'zerotex init' or 'zerotex config -f <file>' first)", err)
	}
	if cfg.Repo == "" {
		cfg.Repo = detectOriginRepo()
	}
	if cfg.Branch == "" {
		cfg.Branch = currentGitBranch()
	}
	return cfg, nil
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func ensureGitRepo(branch string) error {
	if _, err := os.Stat(".git"); os.IsNotExist(err) {
		if err := runGit("init", "-b", branch); err != nil {
			if err2 := runGit("init"); err2 != nil {
				return err2
			}
		}
	}
	return nil
}

func runGit(args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func gitOutput(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	return string(out), err
}

func currentGitBranch() string {
	out, err := gitOutput("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "main"
	}
	b := strings.TrimSpace(out)
	if b == "" || b == "HEAD" {
		return "main"
	}
	return b
}

func detectOriginRepo() string {
	out, err := gitOutput("remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	raw := strings.TrimSpace(out)
	re := regexp.MustCompile(`github\.com[:/]([^/]+/[^/.]+?)(?:\.git)?$`)
	m := re.FindStringSubmatch(raw)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

func writeWorkflowFile(cfg config.Config, overwrite bool) error {
	if !overwrite {
		if _, err := os.Stat(cfg.Workflow); err == nil {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Workflow), 0o755); err != nil {
		return err
	}
	synctexFlag := ""
	artifactPaths := fmt.Sprintf("          path: %s/*.pdf", filepath.ToSlash(cfg.SrcDir))
	if cfg.SyncTeX {
		synctexFlag = "-synctex=1 "
		artifactPaths = fmt.Sprintf("          path: |\n            %s/*.pdf\n            %s/*.synctex.gz",
			filepath.ToSlash(cfg.SrcDir), filepath.ToSlash(cfg.SrcDir))
	}

	wfName := filepath.ToSlash(cfg.Workflow)
	srcSlash := filepath.ToSlash(cfg.SrcDir)
	branch := cfg.Branch
	if branch == "" {
		branch = "main"
	}

	content := fmt.Sprintf(`name: ZeroTeX Build

on:
  push:
    branches: [ %q ]
    paths:
      - "%s/**"
      - "%s"
  workflow_dispatch:

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout repository
        uses: actions/checkout@v4

      - name: Cache TinyTeX
        id: cache-tinytex
        uses: actions/cache@v4
        with:
          path: ~/.TinyTeX
          key: tinytex-${{ runner.os }}-${{ hashFiles('%s') }}
          restore-keys: |
            tinytex-${{ runner.os }}-

      - name: Install TinyTeX (if not cached)
        run: |
          if [ ! -d "$HOME/.TinyTeX/bin/x86_64-linux" ]; then
            wget -qO- "https://yihui.org/tinytex/install-bin-unix.sh" | sh
          fi
          echo "$HOME/.TinyTeX/bin/x86_64-linux" >> "$GITHUB_PATH"

      - name: Compile LaTeX Document
        working-directory: %s
        run: |
          if [ "${{ steps.cache-tinytex.outputs.cache-hit }}" != "true" ]; then
            tlmgr option repository https://mirror.ctan.org/systems/texlive/tlnet
            if ! command -v latexmk >/dev/null 2>&1; then
              tlmgr install latexmk
            fi
            tlmgr install babel-vietnamese babel-english vntex amsmath mathtools booktabs tabularx multirow xcolor colortbl longtable float listings pgf algorithm2e hyperref titlesec fancyhdr enumitem caption mdframed || true
          fi

          for attempt in 1 2 3 4 5; do
            if latexmk -pdf %s-file-line-error -halt-on-error -interaction=nonstopmode %s; then
              exit 0
            fi
            missing=$(grep -oE "File ` + "`" + `[^']+'" *.log | sed -E "s/File ` + "`" + `([^']+)'/\1/" | head -n 5 || true)
            if [ -z "$missing" ]; then
              tail -n 60 *.log
              exit 1
            fi
            installed_any=0
            for f in $missing; do
              pkg=$(tlmgr search --global --file "/$f" 2>/dev/null | sed -n 's/:$//p' | head -n 1 || true)
              if [ -n "$pkg" ]; then
                tlmgr install "$pkg" && installed_any=1
              fi
            done
            if [ "$installed_any" -eq 0 ]; then
              tail -n 60 *.log
              exit 1
            fi
          done
          exit 1

      - name: Upload Artifacts
        uses: actions/upload-artifact@v4
        with:
          name: %s
%s
`, branch, srcSlash, wfName, wfName, srcSlash, synctexFlag, cfg.RootFile, cfg.Artifact, artifactPaths)

	return os.WriteFile(cfg.Workflow, []byte(content), 0o644)
}

func ensureStarterTex(cfg config.Config) error {
	if err := os.MkdirAll(cfg.SrcDir, 0o755); err != nil {
		return err
	}
	texPath := filepath.Join(cfg.SrcDir, cfg.RootFile)
	if _, err := os.Stat(texPath); err == nil {
		return nil
	}
	starter := `\documentclass[12pt,a4paper]{article}
\usepackage[utf8]{inputenc}
\usepackage[T5]{fontenc}
\usepackage[vietnamese]{babel}
\usepackage{amsmath}

\title{` + cfg.ProjectName + `}
\author{ZeroTeX}
\date{\today}

\begin{document}
\maketitle

\section{Hello ZeroTeX}
Compiled remotely on GitHub Actions, synced to RAM disk.
\end{document}
`
	return os.WriteFile(texPath, []byte(starter), 0o644)
}
