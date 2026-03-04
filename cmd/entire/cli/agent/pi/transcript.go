package pi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/entireio/cli/cmd/entire/cli/agent"
)

var (
	_ agent.TranscriptAnalyzer = (*PiAgent)(nil)
	_ agent.TranscriptPreparer = (*PiAgent)(nil)
)

// PrepareTranscript is a no-op for pi because transcripts are written directly to disk.
func (p *PiAgent) PrepareTranscript(_ context.Context, _ string) error { return nil }

// GetTranscriptPosition returns the number of lines in a pi JSONL transcript.
func (p *PiAgent) GetTranscriptPosition(path string) (int, error) {
	if path == "" {
		return 0, nil
	}

	f, err := os.Open(path) //nolint:gosec // controlled transcript path
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to open transcript: %w", err)
	}
	defer f.Close()

	reader := bufio.NewReader(f)
	lineCount := 0

	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				if len(line) > 0 {
					lineCount++
				}
				break
			}
			return 0, fmt.Errorf("failed to read transcript: %w", err)
		}
		lineCount++
	}

	return lineCount, nil
}

// ExtractModifiedFilesFromOffset extracts files modified by tool calls from startOffset onward.
func (p *PiAgent) ExtractModifiedFilesFromOffset(path string, startOffset int) ([]string, int, error) {
	entries, totalLines, err := parseEntriesFromFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}

	activeSet := activeBranchIDSet(entries, "")
	seen := make(map[string]bool)
	var files []string

	for _, item := range entries {
		if item.LineNumber < startOffset || !onActiveBranch(activeSet, item.Entry) {
			continue
		}

		for _, file := range extractModifiedFilesFromEntry(item.Entry) {
			if !seen[file] {
				seen[file] = true
				files = append(files, file)
			}
		}
	}

	return files, totalLines, nil
}

// ExtractModifiedFiles extracts modified files from a raw transcript byte slice.
func ExtractModifiedFiles(data []byte) ([]string, error) {
	entries, _, err := parseEntriesFromBytes(data)
	if err != nil {
		return nil, err
	}

	activeSet := activeBranchIDSet(entries, "")
	seen := make(map[string]bool)
	var files []string

	for _, item := range entries {
		if !onActiveBranch(activeSet, item.Entry) {
			continue
		}
		for _, file := range extractModifiedFilesFromEntry(item.Entry) {
			if !seen[file] {
				seen[file] = true
				files = append(files, file)
			}
		}
	}

	return files, nil
}

// ExtractPrompts extracts user prompts from the active branch starting at fromOffset.
func (p *PiAgent) ExtractPrompts(sessionRef string, fromOffset int) ([]string, error) {
	entries, _, err := parseEntriesFromFile(sessionRef)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to parse transcript: %w", err)
	}

	activeSet := activeBranchIDSet(entries, "")
	var prompts []string

	for _, item := range entries {
		if item.LineNumber < fromOffset || !onActiveBranch(activeSet, item.Entry) {
			continue
		}
		msg := item.Entry.Message
		if msg == nil || msg.Role != "user" {
			continue
		}
		if content := extractTextContent(msg.Content); content != "" {
			prompts = append(prompts, content)
		}
	}

	return prompts, nil
}

// ExtractSummary extracts the latest assistant text from the active branch.
func (p *PiAgent) ExtractSummary(sessionRef string) (string, error) {
	entries, _, err := parseEntriesFromFile(sessionRef)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("failed to parse transcript: %w", err)
	}

	activeSet := activeBranchIDSet(entries, "")
	for i := len(entries) - 1; i >= 0; i-- {
		item := entries[i]
		if !onActiveBranch(activeSet, item.Entry) {
			continue
		}

		msg := item.Entry.Message
		if msg == nil || msg.Role != "assistant" {
			continue
		}

		if summary := extractAssistantText(msg.Content); summary != "" {
			return summary, nil
		}
	}

	return "", nil
}

func parseEntriesFromFile(path string) ([]indexedEntry, int, error) {
	data, err := os.ReadFile(path) //nolint:gosec // controlled transcript path
	if err != nil {
		return nil, 0, err
	}
	return parseEntriesFromBytes(data)
}

func parseEntriesFromBytes(data []byte) ([]indexedEntry, int, error) {
	reader := bufio.NewReader(bytes.NewReader(data))
	var entries []indexedEntry
	lineNumber := 0

	for {
		line, err := reader.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return nil, 0, fmt.Errorf("failed to read transcript: %w", err)
		}

		if len(line) == 0 {
			if err == io.EOF {
				break
			}
			continue
		}

		var rawType struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(line, &rawType) == nil && rawType.Type != "session" {
			var entry PiSessionEntry
			if json.Unmarshal(line, &entry) == nil {
				entries = append(entries, indexedEntry{Entry: entry, LineNumber: lineNumber})
			}
		}

		lineNumber++
		if err == io.EOF {
			break
		}
	}

	return entries, lineNumber, nil
}

func activeBranchIDSet(entries []indexedEntry, explicitLeafID string) map[string]bool {
	byID := make(map[string]PiSessionEntry)
	leafID := explicitLeafID
	lastID := ""

	for _, item := range entries {
		if item.Entry.ID == "" {
			continue
		}
		byID[item.Entry.ID] = item.Entry
		lastID = item.Entry.ID
	}

	if leafID == "" {
		leafID = lastID
	}
	if leafID == "" {
		return nil
	}

	onPath := make(map[string]bool)
	for current := leafID; current != ""; {
		entry, ok := byID[current]
		if !ok {
			break
		}
		onPath[current] = true
		if entry.ParentID == nil {
			break
		}
		current = *entry.ParentID
	}

	if len(onPath) == 0 {
		return nil
	}
	return onPath
}

func onActiveBranch(activeSet map[string]bool, entry PiSessionEntry) bool {
	if activeSet == nil {
		return true
	}
	if entry.ID == "" {
		return false
	}
	return activeSet[entry.ID]
}

func extractModifiedFilesFromEntry(entry PiSessionEntry) []string {
	msg := entry.Message
	if entry.Type != "message" || msg == nil || msg.Role != "assistant" {
		return nil
	}

	var blocks []piContentBlock
	if err := json.Unmarshal(msg.Content, &blocks); err != nil {
		return nil
	}

	seen := make(map[string]bool)
	var files []string
	for _, block := range blocks {
		if block.Type != "toolCall" || block.Name == "" || !fileModificationTools[block.Name] {
			continue
		}
		for _, path := range extractPathsFromToolArguments(block.Name, block.Arguments) {
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			files = append(files, path)
		}
	}

	return files
}

func extractPathsFromToolArguments(toolName string, args map[string]any) []string {
	if len(args) == 0 {
		return nil
	}

	var files []string
	for _, key := range []string{"path", "file_path", "filePath", "filename", "target", "new_path"} {
		if v, ok := args[key].(string); ok && strings.TrimSpace(v) != "" {
			files = append(files, v)
		}
	}

	if fileArray, ok := args["files"].([]any); ok {
		for _, item := range fileArray {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			for _, key := range []string{"path", "file_path", "filePath"} {
				if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
					files = append(files, v)
				}
			}
		}
	}

	if toolName == "bash" {
		if cmd, ok := args["command"].(string); ok {
			files = append(files, extractLikelyPathsFromCommand(cmd)...)
		}
	}

	return files
}

func extractLikelyPathsFromCommand(command string) []string {
	parts := strings.Fields(command)
	var files []string
	for _, part := range parts {
		trimmed := strings.Trim(part, "\"'`(),;")
		if trimmed == "" || strings.HasPrefix(trimmed, "-") {
			continue
		}
		if strings.Contains(trimmed, "/") || strings.Contains(trimmed, ".") {
			files = append(files, trimmed)
		}
	}
	return files
}

func extractTextContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}

	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return strings.TrimSpace(asString)
	}

	var blocks []piContentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return ""
	}

	var parts []string
	for _, block := range blocks {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			parts = append(parts, block.Text)
		}
	}

	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

func extractAssistantText(raw json.RawMessage) string {
	var blocks []piContentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return ""
	}

	var parts []string
	for _, block := range blocks {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			parts = append(parts, block.Text)
		}
	}

	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}
