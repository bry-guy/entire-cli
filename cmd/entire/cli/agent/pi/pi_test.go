package pi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/entireio/cli/cmd/entire/cli/agent"
)

func TestPiAgentIdentity(t *testing.T) {
	t.Parallel()

	ag := &PiAgent{}
	if ag.Name() != agent.AgentNamePi {
		t.Fatalf("Name() = %q, want %q", ag.Name(), agent.AgentNamePi)
	}
	if ag.Type() != agent.AgentTypePi {
		t.Fatalf("Type() = %q, want %q", ag.Type(), agent.AgentTypePi)
	}
	if ag.Description() == "" {
		t.Fatal("Description() should not be empty")
	}
	if dirs := ag.ProtectedDirs(); len(dirs) != 1 || dirs[0] != ".pi" {
		t.Fatalf("ProtectedDirs() = %v, want [.pi]", dirs)
	}
}

func TestGetSessionDir_Override(t *testing.T) {
	t.Parallel()
	if err := os.Setenv("ENTIRE_TEST_PI_PROJECT_DIR", "/tmp/test-pi-dir"); err != nil {
		t.Fatalf("Setenv failed: %v", err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("ENTIRE_TEST_PI_PROJECT_DIR") })

	ag := &PiAgent{}
	dir, err := ag.GetSessionDir("/any/repo")
	if err != nil {
		t.Fatalf("GetSessionDir() error = %v", err)
	}
	if dir != "/tmp/test-pi-dir" {
		t.Fatalf("GetSessionDir() = %q, want /tmp/test-pi-dir", dir)
	}
}

func TestResolveSessionFile_FindsLatest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ag := &PiAgent{}

	id := "123e4567-e89b-12d3-a456-426614174000"
	older := filepath.Join(dir, "2026-01-01T00-00-00-000Z_"+id+".jsonl")
	newer := filepath.Join(dir, "2026-02-01T00-00-00-000Z_"+id+".jsonl")
	if err := os.WriteFile(older, []byte("{}\n"), 0o600); err != nil {
		t.Fatalf("write older failed: %v", err)
	}
	if err := os.WriteFile(newer, []byte("{}\n"), 0o600); err != nil {
		t.Fatalf("write newer failed: %v", err)
	}

	got := ag.ResolveSessionFile(dir, id)
	if got != newer {
		t.Fatalf("ResolveSessionFile() = %q, want %q", got, newer)
	}
}

func TestReadWriteSession(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}

	path := filepath.Join(t.TempDir(), "session.jsonl")
	nativeData := []byte("{\"type\":\"session\"}\n")
	session := &agent.AgentSession{
		SessionID:  "sess-1",
		AgentName:  ag.Name(),
		SessionRef: path,
		NativeData: nativeData,
	}

	if err := ag.WriteSession(context.Background(), session); err != nil {
		t.Fatalf("WriteSession() error = %v", err)
	}

	got, err := ag.ReadSession(&agent.HookInput{SessionID: "sess-1", SessionRef: path})
	if err != nil {
		t.Fatalf("ReadSession() error = %v", err)
	}
	if string(got.NativeData) != string(nativeData) {
		t.Fatalf("NativeData mismatch: %q vs %q", string(got.NativeData), string(nativeData))
	}
}

func TestFormatResumeCommand(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}

	if got := ag.FormatResumeCommand(""); got != "pi --resume" {
		t.Fatalf("FormatResumeCommand(empty) = %q", got)
	}
	if got := ag.FormatResumeCommand("sess-abc"); got == "" {
		t.Fatal("FormatResumeCommand(session) should not be empty")
	}
}

func TestSanitizePathForPi(t *testing.T) {
	t.Parallel()
	got := sanitizePathForPi("/Users/alice/dev/project")
	if got != "--Users-alice-dev-project--" {
		t.Fatalf("sanitizePathForPi() = %q", got)
	}
}
