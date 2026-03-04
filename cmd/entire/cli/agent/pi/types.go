package pi

import "encoding/json"

// Hook payloads sent from the pi extension.
type sessionInfoRaw struct {
	SessionID  string `json:"session_id"`
	SessionRef string `json:"session_ref,omitempty"`
	LeafID     string `json:"leaf_id,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
}

type turnStartRaw struct {
	SessionID  string `json:"session_id"`
	SessionRef string `json:"session_ref,omitempty"`
	Prompt     string `json:"prompt"`
	Model      string `json:"model,omitempty"`
	LeafID     string `json:"leaf_id,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
}

type turnEndRaw struct {
	SessionID  string `json:"session_id"`
	SessionRef string `json:"session_ref,omitempty"`
	Model      string `json:"model,omitempty"`
	LeafID     string `json:"leaf_id,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
}

// Session header (first line in pi JSONL files).
type sessionHeader struct {
	Type      string `json:"type"`
	Version   int    `json:"version"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Cwd       string `json:"cwd"`
}

// PiSessionEntry represents a non-header entry in the JSONL transcript tree.
type PiSessionEntry struct {
	Type       string     `json:"type"`
	ID         string     `json:"id,omitempty"`
	ParentID   *string    `json:"parentId"`
	Timestamp  string     `json:"timestamp,omitempty"`
	Message    *piMessage `json:"message,omitempty"`
	Summary    string     `json:"summary,omitempty"`
	FromID     string     `json:"fromId,omitempty"`
	FirstKept  string     `json:"firstKeptEntryId,omitempty"`
	CustomType string     `json:"customType,omitempty"`
}

type piMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content,omitempty"`
	ToolCallID string          `json:"toolCallId,omitempty"`
	ToolName   string          `json:"toolName,omitempty"`
	Timestamp  int64           `json:"timestamp,omitempty"`
	Details    json.RawMessage `json:"details,omitempty"`
}

type piContentBlock struct {
	Type      string         `json:"type"`
	Text      string         `json:"text,omitempty"`
	Thinking  string         `json:"thinking,omitempty"`
	ID        string         `json:"id,omitempty"`
	Name      string         `json:"name,omitempty"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

type indexedEntry struct {
	Entry      PiSessionEntry
	LineNumber int
}

// tools that can modify files on disk.
var fileModificationTools = map[string]bool{
	"edit":  true,
	"write": true,
	"bash":  true,
}
