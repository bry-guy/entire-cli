// Package pi implements the Agent interface for pi coding agent.
package pi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/entireio/cli/cmd/entire/cli/agent"
	"github.com/entireio/cli/cmd/entire/cli/agent/types"
	"github.com/entireio/cli/cmd/entire/cli/paths"
)

//nolint:gochecknoinits // Agent self-registration is the intended pattern
func init() {
	agent.Register(agent.AgentNamePi, NewPiAgent)
}

// PiAgent implements the Agent interface for pi.
//
//nolint:revive // PiAgent is clearer than Agent in this context
type PiAgent struct{}

// NewPiAgent creates a new pi agent instance.
func NewPiAgent() agent.Agent {
	return &PiAgent{}
}

// Name returns the agent registry key.
func (p *PiAgent) Name() types.AgentName { return agent.AgentNamePi }

// Type returns the agent type identifier.
func (p *PiAgent) Type() types.AgentType { return agent.AgentTypePi }

// Description returns a human-readable description.
func (p *PiAgent) Description() string { return "pi - terminal coding agent" }

func (p *PiAgent) IsPreview() bool { return true }

// DetectPresence checks if pi is configured in the repository.
func (p *PiAgent) DetectPresence(ctx context.Context) (bool, error) {
	repoRoot, err := paths.WorktreeRoot(ctx)
	if err != nil {
		repoRoot = "."
	}

	if _, err := os.Stat(filepath.Join(repoRoot, ".pi")); err == nil {
		return true, nil
	}

	return false, nil
}

// ProtectedDirs returns directories that pi uses for config/state.
func (p *PiAgent) ProtectedDirs() []string { return []string{".pi"} }

// GetSessionID extracts the session ID from hook input.
func (p *PiAgent) GetSessionID(input *agent.HookInput) string { return input.SessionID }

// ResolveSessionFile returns the path to a pi session file.
// pi names files as <timestamp>_<uuid>.jsonl.
func (p *PiAgent) ResolveSessionFile(sessionDir, agentSessionID string) string {
	pattern := filepath.Join(sessionDir, "*_"+agentSessionID+".jsonl")
	matches, err := filepath.Glob(pattern)
	if err == nil && len(matches) > 0 {
		sort.Strings(matches)
		return matches[len(matches)-1]
	}

	return filepath.Join(sessionDir, agentSessionID+".jsonl")
}

// GetSessionDir returns the directory where pi stores session transcripts.
// Layout: ~/.pi/agent/sessions/--<repo-path-with-slashes-replaced>--/
func (p *PiAgent) GetSessionDir(repoPath string) (string, error) {
	if override := os.Getenv("ENTIRE_TEST_PI_PROJECT_DIR"); override != "" {
		return override, nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	projectDir := sanitizePathForPi(repoPath)
	return filepath.Join(homeDir, ".pi", "agent", "sessions", projectDir), nil
}

// ReadSession reads a session from pi's storage (JSONL transcript file).
func (p *PiAgent) ReadSession(input *agent.HookInput) (*agent.AgentSession, error) {
	if input.SessionRef == "" {
		return nil, errors.New("session reference (transcript path) is required")
	}

	data, err := os.ReadFile(input.SessionRef)
	if err != nil {
		return nil, fmt.Errorf("failed to read transcript: %w", err)
	}

	modifiedFiles, _ := ExtractModifiedFiles(data)

	return &agent.AgentSession{
		SessionID:     input.SessionID,
		AgentName:     p.Name(),
		SessionRef:    input.SessionRef,
		StartTime:     time.Now(),
		NativeData:    data,
		ModifiedFiles: modifiedFiles,
	}, nil
}

// WriteSession writes a session transcript to pi's storage.
func (p *PiAgent) WriteSession(_ context.Context, session *agent.AgentSession) error {
	if session == nil {
		return errors.New("session is nil")
	}

	if session.AgentName != "" && session.AgentName != p.Name() {
		return fmt.Errorf("session belongs to agent %q, not %q", session.AgentName, p.Name())
	}

	if session.SessionRef == "" {
		return errors.New("session reference (transcript path) is required")
	}

	if len(session.NativeData) == 0 {
		return errors.New("session has no native data to write")
	}

	if err := os.MkdirAll(filepath.Dir(session.SessionRef), 0o750); err != nil {
		return fmt.Errorf("failed to create session directory: %w", err)
	}

	if err := os.WriteFile(session.SessionRef, session.NativeData, 0o600); err != nil {
		return fmt.Errorf("failed to write transcript: %w", err)
	}

	return nil
}

// FormatResumeCommand returns an instruction to resume a pi session.
func (p *PiAgent) FormatResumeCommand(sessionID string) string {
	if strings.TrimSpace(sessionID) == "" {
		return "pi --resume"
	}
	return "pi --resume  # select session " + sessionID
}

// ReadTranscript reads the raw JSONL transcript bytes for a session.
func (p *PiAgent) ReadTranscript(sessionRef string) ([]byte, error) {
	data, err := os.ReadFile(sessionRef) //nolint:gosec // path comes from hook/session state
	if err != nil {
		return nil, fmt.Errorf("failed to read transcript: %w", err)
	}
	return data, nil
}

// ChunkTranscript splits a JSONL transcript at line boundaries.
func (p *PiAgent) ChunkTranscript(_ context.Context, content []byte, maxSize int) ([][]byte, error) {
	chunks, err := agent.ChunkJSONL(content, maxSize)
	if err != nil {
		return nil, fmt.Errorf("failed to chunk JSONL transcript: %w", err)
	}
	return chunks, nil
}

// ReassembleTranscript concatenates JSONL chunks with newlines.
func (p *PiAgent) ReassembleTranscript(chunks [][]byte) ([]byte, error) {
	return agent.ReassembleJSONL(chunks), nil
}

// sanitizePathForPi converts an absolute path to pi's session directory format.
// Example: /Users/alice/dev/project -> --Users-alice-dev-project--
var slashRegex = regexp.MustCompile(`/+`)

func sanitizePathForPi(path string) string {
	path = filepath.ToSlash(filepath.Clean(path))
	path = slashRegex.ReplaceAllString(path, "/")
	path = strings.TrimPrefix(path, "/")
	path = strings.ReplaceAll(path, "/", "-")
	if path == "" || path == "." {
		path = "root"
	}
	return "--" + path + "--"
}
