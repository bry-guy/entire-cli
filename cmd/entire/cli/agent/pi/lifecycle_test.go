package pi

import (
	"context"
	"strings"
	"testing"

	"github.com/entireio/cli/cmd/entire/cli/agent"
)

func TestHookNames(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}
	names := ag.HookNames()
	if len(names) != 5 {
		t.Fatalf("HookNames() len = %d, want 5", len(names))
	}
}

func TestParseHookEvent_SessionStart(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}

	input := `{"session_id":"sess-1","session_ref":"/tmp/sess-1.jsonl","leaf_id":"leaf-1"}`
	event, err := ag.ParseHookEvent(context.Background(), HookNameSessionStart, strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseHookEvent() error = %v", err)
	}
	if event == nil || event.Type != agent.SessionStart {
		t.Fatalf("expected SessionStart event, got %#v", event)
	}
	if event.SessionRef != "/tmp/sess-1.jsonl" {
		t.Fatalf("SessionRef = %q", event.SessionRef)
	}
	if event.Metadata["active_leaf_id"] != "leaf-1" {
		t.Fatalf("active_leaf_id metadata missing")
	}
}

func TestParseHookEvent_TurnStart(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}

	input := `{"session_id":"sess-2","session_ref":"/tmp/sess-2.jsonl","prompt":"fix bug","model":"gpt-5"}`
	event, err := ag.ParseHookEvent(context.Background(), HookNameTurnStart, strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseHookEvent() error = %v", err)
	}
	if event == nil || event.Type != agent.TurnStart {
		t.Fatalf("expected TurnStart event, got %#v", event)
	}
	if event.Prompt != "fix bug" {
		t.Fatalf("Prompt = %q", event.Prompt)
	}
	if event.Model != "gpt-5" {
		t.Fatalf("Model = %q", event.Model)
	}
}

func TestParseHookEvent_TurnEnd(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}

	input := `{"session_id":"sess-3","session_ref":"/tmp/sess-3.jsonl","model":"gpt-5"}`
	event, err := ag.ParseHookEvent(context.Background(), HookNameTurnEnd, strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseHookEvent() error = %v", err)
	}
	if event == nil || event.Type != agent.TurnEnd {
		t.Fatalf("expected TurnEnd event, got %#v", event)
	}
	if event.SessionRef != "/tmp/sess-3.jsonl" {
		t.Fatalf("SessionRef = %q", event.SessionRef)
	}
}

func TestParseHookEvent_CompactionAndSessionEnd(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}

	for _, tc := range []struct {
		hookName string
		wantType agent.EventType
	}{
		{HookNameCompaction, agent.Compaction},
		{HookNameSessionEnd, agent.SessionEnd},
	} {
		tc := tc
		t.Run(tc.hookName, func(t *testing.T) {
			t.Parallel()
			event, err := ag.ParseHookEvent(context.Background(), tc.hookName, strings.NewReader(`{"session_id":"sess-4"}`))
			if err != nil {
				t.Fatalf("ParseHookEvent() error = %v", err)
			}
			if event == nil || event.Type != tc.wantType {
				t.Fatalf("expected %v event, got %#v", tc.wantType, event)
			}
		})
	}
}

func TestParseHookEvent_UnknownHook(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}
	event, err := ag.ParseHookEvent(context.Background(), "unknown-hook", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("ParseHookEvent() error = %v", err)
	}
	if event != nil {
		t.Fatalf("expected nil event for unknown hook, got %#v", event)
	}
}

func TestParseHookEvent_EmptyAndMalformedInput(t *testing.T) {
	t.Parallel()
	ag := &PiAgent{}

	if _, err := ag.ParseHookEvent(context.Background(), HookNameSessionStart, strings.NewReader("")); err == nil {
		t.Fatal("expected error for empty input")
	}
	if _, err := ag.ParseHookEvent(context.Background(), HookNameSessionStart, strings.NewReader("not json")); err == nil {
		t.Fatal("expected error for malformed json")
	}
}
