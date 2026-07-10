package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	for _, args := range [][]string{{"init"}, {"config", "user.name", "Test User"}, {"config", "user.email", "test@example.com"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write readme: %v", err)
	}
	for _, args := range [][]string{{"add", "README.md"}, {"commit", "-m", "initial"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
		}
	}

	return dir
}

func installStubSudo(t *testing.T, dir string) {
	t.Helper()
	stub := "#!/bin/sh\nexec \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "sudo"), []byte(stub), 0o755); err != nil {
		t.Fatalf("write sudo stub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nixos-rebuild"), []byte(stub), 0o755); err != nil {
		t.Fatalf("write nixos-rebuild stub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nix-collect-garbage"), []byte(stub), 0o755); err != nil {
		t.Fatalf("write nix-collect-garbage stub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nix-store"), []byte(stub), 0o755); err != nil {
		t.Fatalf("write nix-store stub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nix"), []byte(stub), 0o755); err != nil {
		t.Fatalf("write nix stub: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestNewNixOSManagerUsesEnv(t *testing.T) {
	t.Setenv("NIXOS_DIR", "/tmp/nixos")
	m := NewNixOSManager()
	if m.NIXOSDir != "/tmp/nixos" {
		t.Fatalf("expected env dir, got %q", m.NIXOSDir)
	}
}

func TestSelectBranchUsesDefaultWhenInputEmpty(t *testing.T) {
	repoDir := initGitRepo(t)
	m := &NixOSManager{NIXOSDir: repoDir}
	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	if _, err := w.WriteString("\n"); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	if err := selectBranch(m); err != nil {
		t.Fatalf("selectBranch returned error: %v", err)
	}
	if m.Branch != gitDefaultBranch {
		t.Fatalf("expected default branch %q, got %q", gitDefaultBranch, m.Branch)
	}
}

func TestCommitIfDirtyAndCheckoutPull(t *testing.T) {
	repoDir := initGitRepo(t)
	installStubSudo(t, repoDir)
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("hello again\n"), 0o644); err != nil {
		t.Fatalf("modify file: %v", err)
	}

	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	if _, err := w.WriteString("y\ncommit message\n"); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	os.Stdin = r
	defer func() { os.Stdin = oldStdin }()

	m := &NixOSManager{NIXOSDir: repoDir, Branch: gitDefaultBranch}
	if err := commitIfDirty(m); err != nil {
		t.Fatalf("commitIfDirty returned error: %v", err)
	}
	if err := checkoutAndPull(m); err != nil {
		t.Fatalf("checkoutAndPull returned error: %v", err)
	}

	status, err := m.gitCmd("status", "--porcelain")
	if err != nil {
		t.Fatalf("status check failed: %v", err)
	}
	if status != "" {
		t.Fatalf("expected clean repo, got %q", status)
	}
}

func TestRunLegacyUsesSudo(t *testing.T) {
	repoDir := initGitRepo(t)
	installStubSudo(t, repoDir)

	m := &NixOSManager{NIXOSDir: repoDir}
	runLegacy(m)
}
