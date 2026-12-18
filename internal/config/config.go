package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const DefaultConfigFile = "zerotex.json"

type Config struct {
	ProjectName string `json:"project_name"`
	Repo        string `json:"repo"`        // "owner/repo"
	Branch      string `json:"branch"`      // e.g. "main"
	SrcDir      string `json:"src_dir"`     // e.g. "src" or "test-latex"
	RootFile    string `json:"root_file"`   // e.g. "main.tex"
	Workflow    string `json:"workflow"`    // e.g. ".github/workflows/zerotex.yml"
	Artifact    string `json:"artifact"`    // e.g. "zerotex-pdf"
	OutDir      string `json:"out_dir"`              // default "out" (disk), or "/dev/shm/..." when ram=true
	SymlinkDir  string `json:"symlink_dir,omitempty"` // optional symlink e.g. "ram_tmp"
	RAM         bool   `json:"ram,omitempty"`         // store outputs in /dev/shm (Linux) or %TEMP% (Windows)
	SyncTeX     bool   `json:"synctex"`
	IntervalSec int    `json:"interval_sec"`
}

func DefaultRAMOutDir(projectName string) string {
	safe := strings.ReplaceAll(strings.TrimSpace(projectName), " ", "_")
	if safe == "" {
		safe = "project"
	}
	if runtime.GOOS == "linux" {
		if info, err := os.Stat("/dev/shm"); err == nil && info.IsDir() {
			return filepath.Join("/dev/shm", "zerotex_"+safe)
		}
	}
	return filepath.Join(os.TempDir(), "zerotex_"+safe)
}

func DefaultConfig(projectName, repo, branch string, useRAM bool) Config {
	if branch == "" {
		branch = "main"
	}
	outDir := "out"
	symlinkDir := ""
	if useRAM {
		outDir = DefaultRAMOutDir(projectName)
		symlinkDir = "ram_tmp"
	}
	return Config{
		ProjectName: projectName,
		Repo:        repo,
		Branch:      branch,
		SrcDir:      "src",
		RootFile:    "main.tex",
		Workflow:    ".github/workflows/zerotex.yml",
		Artifact:    "zerotex-pdf",
		OutDir:      outDir,
		SymlinkDir:  symlinkDir,
		RAM:         useRAM,
		SyncTeX:     true,
		IntervalSec: 10,
	}
}

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	if cfg.ProjectName == "" {
		cfg.ProjectName = "project"
	}
	if cfg.SrcDir == "" {
		cfg.SrcDir = "src"
	}
	if cfg.RootFile == "" {
		cfg.RootFile = "main.tex"
	}
	if cfg.Workflow == "" {
		cfg.Workflow = ".github/workflows/zerotex.yml"
	}
	if cfg.Artifact == "" {
		cfg.Artifact = "zerotex-pdf"
	}
	if cfg.OutDir == "" {
		if cfg.RAM {
			cfg.OutDir = DefaultRAMOutDir(cfg.ProjectName)
			if cfg.SymlinkDir == "" {
				cfg.SymlinkDir = "ram_tmp"
			}
		} else {
			cfg.OutDir = "out"
		}
	}
	if cfg.IntervalSec <= 0 {
		cfg.IntervalSec = 10
	}
	return cfg, nil
}

func Save(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func (c Config) OwnerRepo() (string, string, error) {
	parts := strings.Split(strings.TrimSpace(c.Repo), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid repo %q (expected owner/repo)", c.Repo)
	}
	return parts[0], parts[1], nil
}

func (c Config) PIDFile() string {
	return filepath.Join(c.OutDir, "zerotex_poll.pid")
}

func (c Config) LogFile() string {
	return filepath.Join(c.OutDir, "zerotex_poll.log")
}

// Apply ensures out_dir, symlink_dir, .vscode/settings.json, and .gitignore exist.
func Apply(cfg Config) error {
	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		return fmt.Errorf("create out_dir %q: %w", cfg.OutDir, err)
	}

	outTarget := cfg.OutDir
	if !filepath.IsAbs(cfg.OutDir) {
		outTarget = "%WORKSPACE_FOLDER%/" + filepath.ToSlash(cfg.OutDir)
	}
	if cfg.SymlinkDir != "" {
		_ = os.Remove(cfg.SymlinkDir)
		if err := os.Symlink(cfg.OutDir, cfg.SymlinkDir); err == nil {
			outTarget = "%WORKSPACE_FOLDER%/" + filepath.ToSlash(cfg.SymlinkDir)
		}
	}

	if err := writeVSCodeSettings(outTarget); err != nil {
		return err
	}
	ignoreEntries := []string{".vscode/"}
	if !filepath.IsAbs(cfg.OutDir) {
		ignoreEntries = append(ignoreEntries, strings.TrimSuffix(filepath.ToSlash(cfg.OutDir), "/")+"/")
	}
	if cfg.SymlinkDir != "" {
		ignoreEntries = append(ignoreEntries, cfg.SymlinkDir)
	}
	if err := ensureGitIgnore(ignoreEntries); err != nil {
		return err
	}
	return nil
}

func writeVSCodeSettings(outDirSetting string) error {
	if err := os.MkdirAll(".vscode", 0o755); err != nil {
		return err
	}
	settingsPath := filepath.Join(".vscode", "settings.json")
	settings := map[string]any{}
	if raw, err := os.ReadFile(settingsPath); err == nil {
		_ = json.Unmarshal(raw, &settings)
	}
	settings["latex-workshop.latex.outDir"] = outDirSetting
	settings["latex-workshop.latex.autoBuild.run"] = "never"

	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(settingsPath, data, 0o644)
}

func ensureGitIgnore(entries []string) error {
	existing := ""
	if raw, err := os.ReadFile(".gitignore"); err == nil {
		existing = string(raw)
	}
	lines := strings.Split(existing, "\n")
	seen := map[string]bool{}
	for _, l := range lines {
		seen[strings.TrimSpace(l)] = true
	}

	var toAdd []string
	for _, entry := range entries {
		e := strings.TrimSpace(entry)
		if e != "" && !seen[e] {
			toAdd = append(toAdd, e)
			seen[e] = true
		}
	}
	if len(toAdd) == 0 {
		return nil
	}

	f, err := os.OpenFile(".gitignore", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	if existing != "" && !strings.HasSuffix(existing, "\n") {
		if _, err := f.WriteString("\n"); err != nil {
			return err
		}
	}
	for _, e := range toAdd {
		if _, err := f.WriteString(e + "\n"); err != nil {
			return err
		}
	}
	return nil
}
