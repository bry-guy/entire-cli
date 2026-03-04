package pi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Note: no t.Parallel() because tests use t.Chdir().

func TestInstallHooks_FreshInstall(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ag := &PiAgent{}

	count, err := ag.InstallHooks(context.Background(), false, false)
	if err != nil {
		t.Fatalf("InstallHooks() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("InstallHooks() count = %d, want 1", count)
	}

	extPath := filepath.Join(dir, ".pi", "extensions", "entire.ts")
	data, err := os.ReadFile(extPath)
	if err != nil {
		t.Fatalf("failed to read extension file: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, `const ENTIRE_CMD = "entire"`) {
		t.Fatalf("extension does not contain production ENTIRE_CMD")
	}
	if !strings.Contains(content, entireMarker) {
		t.Fatalf("extension does not contain Entire marker")
	}
}

func TestInstallHooks_Idempotent(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ag := &PiAgent{}

	if _, err := ag.InstallHooks(context.Background(), false, false); err != nil {
		t.Fatalf("first InstallHooks() error = %v", err)
	}
	count, err := ag.InstallHooks(context.Background(), false, false)
	if err != nil {
		t.Fatalf("second InstallHooks() error = %v", err)
	}
	if count != 0 {
		t.Fatalf("second InstallHooks() count = %d, want 0", count)
	}
}

func TestInstallHooks_LocalDev(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ag := &PiAgent{}

	count, err := ag.InstallHooks(context.Background(), true, false)
	if err != nil {
		t.Fatalf("InstallHooks(localDev) error = %v", err)
	}
	if count != 1 {
		t.Fatalf("InstallHooks(localDev) count = %d, want 1", count)
	}

	extPath := filepath.Join(dir, ".pi", "extensions", "entire.ts")
	data, err := os.ReadFile(extPath)
	if err != nil {
		t.Fatalf("read extension failed: %v", err)
	}
	if !strings.Contains(string(data), "go run ${PI_PROJECT_DIR}/cmd/entire/main.go") {
		t.Fatalf("local-dev extension missing go run command")
	}
}

func TestInstallHooks_ForceReinstall(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ag := &PiAgent{}

	if _, err := ag.InstallHooks(context.Background(), false, false); err != nil {
		t.Fatalf("first InstallHooks() error = %v", err)
	}
	count, err := ag.InstallHooks(context.Background(), false, true)
	if err != nil {
		t.Fatalf("force InstallHooks() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("force InstallHooks() count = %d, want 1", count)
	}
}

func TestUninstallHooks(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ag := &PiAgent{}

	if _, err := ag.InstallHooks(context.Background(), false, false); err != nil {
		t.Fatalf("InstallHooks() error = %v", err)
	}
	if err := ag.UninstallHooks(context.Background()); err != nil {
		t.Fatalf("UninstallHooks() error = %v", err)
	}

	extPath := filepath.Join(dir, ".pi", "extensions", "entire.ts")
	if _, err := os.Stat(extPath); !os.IsNotExist(err) {
		t.Fatalf("extension file still exists after uninstall")
	}
}

func TestAreHooksInstalled(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	ag := &PiAgent{}

	if ag.AreHooksInstalled(context.Background()) {
		t.Fatal("hooks should not be installed initially")
	}
	if _, err := ag.InstallHooks(context.Background(), false, false); err != nil {
		t.Fatalf("InstallHooks() error = %v", err)
	}
	if !ag.AreHooksInstalled(context.Background()) {
		t.Fatal("hooks should be installed")
	}
}
