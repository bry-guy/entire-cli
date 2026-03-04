package pi

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/entireio/cli/cmd/entire/cli/agent"
	"github.com/entireio/cli/cmd/entire/cli/paths"
	"github.com/entireio/cli/cmd/entire/cli/validation"
)

const (
	HookNameSessionStart = "session-start"
	HookNameSessionEnd   = "session-end"
	HookNameTurnStart    = "turn-start"
	HookNameTurnEnd      = "turn-end"
	HookNameCompaction   = "compaction"
)

// HookNames returns the hook verbs this agent supports.
func (p *PiAgent) HookNames() []string {
	return []string{
		HookNameSessionStart,
		HookNameSessionEnd,
		HookNameTurnStart,
		HookNameTurnEnd,
		HookNameCompaction,
	}
}

// ParseHookEvent translates pi hook calls into normalized lifecycle events.
func (p *PiAgent) ParseHookEvent(ctx context.Context, hookName string, stdin io.Reader) (*agent.Event, error) {
	switch hookName {
	case HookNameSessionStart:
		raw, err := agent.ReadAndParseHookInput[sessionInfoRaw](stdin)
		if err != nil {
			return nil, err
		}
		return p.parseSessionEvent(ctx, agent.SessionStart, raw)

	case HookNameSessionEnd:
		raw, err := agent.ReadAndParseHookInput[sessionInfoRaw](stdin)
		if err != nil {
			return nil, err
		}
		return p.parseSessionEvent(ctx, agent.SessionEnd, raw)

	case HookNameCompaction:
		raw, err := agent.ReadAndParseHookInput[sessionInfoRaw](stdin)
		if err != nil {
			return nil, err
		}
		return p.parseSessionEvent(ctx, agent.Compaction, raw)

	case HookNameTurnStart:
		raw, err := agent.ReadAndParseHookInput[turnStartRaw](stdin)
		if err != nil {
			return nil, err
		}
		if err := validation.ValidateSessionID(raw.SessionID); err != nil {
			return nil, fmt.Errorf("invalid turn-start event: %w", err)
		}
		return &agent.Event{
			Type:       agent.TurnStart,
			SessionID:  raw.SessionID,
			SessionRef: p.resolveTranscriptRef(ctx, raw.SessionID, raw.SessionRef),
			Prompt:     raw.Prompt,
			Model:      raw.Model,
			Timestamp:  time.Now(),
			Metadata:   metadataFromLeaf(raw.LeafID),
		}, nil

	case HookNameTurnEnd:
		raw, err := agent.ReadAndParseHookInput[turnEndRaw](stdin)
		if err != nil {
			return nil, err
		}
		if err := validation.ValidateSessionID(raw.SessionID); err != nil {
			return nil, fmt.Errorf("invalid turn-end event: %w", err)
		}
		return &agent.Event{
			Type:       agent.TurnEnd,
			SessionID:  raw.SessionID,
			SessionRef: p.resolveTranscriptRef(ctx, raw.SessionID, raw.SessionRef),
			Model:      raw.Model,
			Timestamp:  time.Now(),
			Metadata:   metadataFromLeaf(raw.LeafID),
		}, nil

	default:
		return nil, nil //nolint:nilnil // unknown hooks are no-ops
	}
}

func (p *PiAgent) parseSessionEvent(ctx context.Context, eventType agent.EventType, raw *sessionInfoRaw) (*agent.Event, error) {
	if err := validation.ValidateSessionID(raw.SessionID); err != nil {
		return nil, fmt.Errorf("invalid %s event: %w", eventType.String(), err)
	}

	return &agent.Event{
		Type:       eventType,
		SessionID:  raw.SessionID,
		SessionRef: p.resolveTranscriptRef(ctx, raw.SessionID, raw.SessionRef),
		Timestamp:  time.Now(),
		Metadata:   metadataFromLeaf(raw.LeafID),
	}, nil
}

func metadataFromLeaf(leafID string) map[string]string {
	if leafID == "" {
		return nil
	}
	return map[string]string{"active_leaf_id": leafID}
}

func (p *PiAgent) resolveTranscriptRef(ctx context.Context, sessionID, rawRef string) string {
	if rawRef != "" {
		return rawRef
	}

	repoRoot, err := paths.WorktreeRoot(ctx)
	if err != nil {
		repoRoot = "."
	}

	sessionDir, err := p.GetSessionDir(repoRoot)
	if err == nil {
		resolved := p.ResolveSessionFile(sessionDir, sessionID)
		if _, statErr := os.Stat(resolved); statErr == nil {
			return resolved
		}
	}

	// Fallback: search globally under ~/.pi/agent/sessions/*/ for this session ID.
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	pattern := filepath.Join(homeDir, ".pi", "agent", "sessions", "*", "*_"+sessionID+".jsonl")
	matches, err := filepath.Glob(pattern)
	if err == nil && len(matches) > 0 {
		return matches[len(matches)-1]
	}

	if sessionDir != "" {
		return p.ResolveSessionFile(sessionDir, sessionID)
	}
	return ""
}
