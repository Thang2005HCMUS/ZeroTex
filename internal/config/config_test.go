package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultConfigDisk(t *testing.T) {
	cfg := DefaultConfig("my-paper", "user/my-paper", "main", false)
	if cfg.OutDir != "out" {
		t.Fatalf("expected disk out_dir 'out', got %q", cfg.OutDir)
	}
	if cfg.SymlinkDir != "" {
		t.Fatalf("expected empty symlink_dir in disk mode, got %q", cfg.SymlinkDir)
	}
	if cfg.RAM {
		t.Fatalf("expected ram=false by default")
	}
}

func TestDefaultConfigRAM(t *testing.T) {
	cfg := DefaultConfig("my-paper", "user/my-paper", "main", true)
	if !cfg.RAM {
		t.Fatalf("expected ram=true")
	}
	if cfg.SymlinkDir != "ram_tmp" {
		t.Fatalf("expected symlink_dir 'ram_tmp', got %q", cfg.SymlinkDir)
	}
	if cfg.OutDir == "" || cfg.OutDir == "out" {
		t.Fatalf("expected RAM out_dir, got %q", cfg.OutDir)
	}
}

func TestSaveAndLoadConfig(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "zerotex.json")

	orig := DefaultConfig("demo", "octocat/demo", "main", false)
	orig.SrcDir = "latex"
	if err := Save(path, orig); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.SrcDir != "latex" || loaded.OutDir != "out" {
		t.Fatalf("unexpected loaded config: %+v", loaded)
	}

	owner, repo, err := loaded.OwnerRepo()
	if err != nil || owner != "octocat" || repo != "demo" {
		t.Fatalf("OwnerRepo() = (%q, %q, %v)", owner, repo, err)
	}
}
