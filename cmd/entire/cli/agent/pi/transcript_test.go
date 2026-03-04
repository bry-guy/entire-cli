package pi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeTranscript(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write transcript: %v", err)
	}
	return path
}

const linearTranscript = `{"type":"session","version":3,"id":"sess-linear","timestamp":"2026-01-01T00:00:00Z","cwd":"/repo"}
{"type":"message","id":"u1","parentId":null,"timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":[{"type":"text","text":"fix main"}]}}
{"type":"message","id":"a1","parentId":"u1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"tc1","name":"edit","arguments":{"path":"main.go"}},{"type":"text","text":"done"}]}}
{"type":"message","id":"u2","parentId":"a1","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":[{"type":"text","text":"add util"}]}}
{"type":"message","id":"a2","parentId":"u2","timestamp":"2026-01-01T00:00:04Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"tc2","name":"write","arguments":{"file_path":"util.go"}},{"type":"text","text":"implemented util"}]}}
`

const branchedTranscript = `{"type":"session","version":3,"id":"sess-branch","timestamp":"2026-01-01T00:00:00Z","cwd":"/repo"}
{"type":"message","id":"u1","parentId":null,"timestamp":"2026-01-01T00:00:01Z","message":{"role":"user","content":[{"type":"text","text":"start"}]}}
{"type":"message","id":"a1","parentId":"u1","timestamp":"2026-01-01T00:00:02Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"tc1","name":"edit","arguments":{"path":"a.go"}}]}}
{"type":"message","id":"u2","parentId":"a1","timestamp":"2026-01-01T00:00:03Z","message":{"role":"user","content":[{"type":"text","text":"branch a"}]}}
{"type":"message","id":"a2","parentId":"u2","timestamp":"2026-01-01T00:00:04Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"tc2","name":"write","arguments":{"path":"a2.go"}}]}}
{"type":"branch_summary","id":"b1","parentId":"u1","timestamp":"2026-01-01T00:00:05Z","fromId":"a2","summary":"switch branch"}
{"type":"message","id":"u3","parentId":"b1","timestamp":"2026-01-01T00:00:06Z","message":{"role":"user","content":[{"type":"text","text":"branch b"}]}}
{"type":"message","id":"a3","parentId":"u3","timestamp":"2026-01-01T00:00:07Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"tc3","name":"write","arguments":{"path":"b.go"}},{"type":"text","text":"branch b done"}]}}
`

func TestGetTranscriptPosition(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}
	path := writeTranscript(t, linearTranscript)

	pos, err := ag.GetTranscriptPosition(path)
	if err != nil {
		t.Fatalf("GetTranscriptPosition() error = %v", err)
	}
	if pos != 5 {
		t.Fatalf("GetTranscriptPosition() = %d, want 5", pos)
	}
}

func TestExtractPrompts(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}
	path := writeTranscript(t, linearTranscript)

	prompts, err := ag.ExtractPrompts(path, 0)
	if err != nil {
		t.Fatalf("ExtractPrompts() error = %v", err)
	}
	if len(prompts) != 2 {
		t.Fatalf("ExtractPrompts() len = %d, want 2 (%v)", len(prompts), prompts)
	}
	if prompts[0] != "fix main" || prompts[1] != "add util" {
		t.Fatalf("unexpected prompts: %v", prompts)
	}

	prompts, err = ag.ExtractPrompts(path, 3)
	if err != nil {
		t.Fatalf("ExtractPrompts(fromOffset) error = %v", err)
	}
	if len(prompts) != 1 || prompts[0] != "add util" {
		t.Fatalf("ExtractPrompts(fromOffset) = %v", prompts)
	}
}

func TestExtractSummary(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}
	path := writeTranscript(t, linearTranscript)

	summary, err := ag.ExtractSummary(path)
	if err != nil {
		t.Fatalf("ExtractSummary() error = %v", err)
	}
	if summary != "implemented util" {
		t.Fatalf("ExtractSummary() = %q, want %q", summary, "implemented util")
	}
}

func TestExtractModifiedFilesFromOffset(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}
	path := writeTranscript(t, linearTranscript)

	files, pos, err := ag.ExtractModifiedFilesFromOffset(path, 0)
	if err != nil {
		t.Fatalf("ExtractModifiedFilesFromOffset() error = %v", err)
	}
	if pos != 5 {
		t.Fatalf("position = %d, want 5", pos)
	}
	if len(files) != 2 {
		t.Fatalf("files len = %d, want 2 (%v)", len(files), files)
	}

	files, _, err = ag.ExtractModifiedFilesFromOffset(path, 4)
	if err != nil {
		t.Fatalf("ExtractModifiedFilesFromOffset(fromOffset) error = %v", err)
	}
	if len(files) != 1 || files[0] != "util.go" {
		t.Fatalf("files from offset = %v, want [util.go]", files)
	}
}

func TestExtractModifiedFiles_UsesActiveBranch(t *testing.T) {
	t.Parallel()
	files, err := ExtractModifiedFiles([]byte(branchedTranscript))
	if err != nil {
		t.Fatalf("ExtractModifiedFiles() error = %v", err)
	}
	if len(files) != 1 || files[0] != "b.go" {
		t.Fatalf("ExtractModifiedFiles() = %v, want [b.go]", files)
	}
}

func TestChunkAndReassemble(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}
	content := []byte(linearTranscript)

	chunks, err := ag.ChunkTranscript(context.Background(), content, 320)
	if err != nil {
		t.Fatalf("ChunkTranscript() error = %v", err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}

	reassembled, err := ag.ReassembleTranscript(chunks)
	if err != nil {
		t.Fatalf("ReassembleTranscript() error = %v", err)
	}
	if len(reassembled) == 0 {
		t.Fatal("reassembled transcript is empty")
	}
}
