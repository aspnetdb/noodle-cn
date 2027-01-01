package parse

import (
	"encoding/json"
	"fmt"
	"strings"
)

// LogAdapter parses one NDJSON line into canonical events.
type LogAdapter interface {
	Parse(line []byte) ([]CanonicalEvent, error)
}

// Registry resolves provider adapters by name.
type Registry struct {
	adapters map[string]LogAdapter
}

var codexLineTypes = map[string]struct{}{
	"event_msg":      {},
	"response_item":  {},
	"session_meta":   {},
	"turn_context":   {},
	"thread.started": {},
	"turn.started":   {},
	"turn.completed": {},
	"item.started":   {},
	"item.completed": {},
	"compacted":      {},
}

var claudeLineTypes = map[string]struct{}{
	"system":           {},
	"assistant":        {},
	"result":           {},
	"stream_event":     {},
	"user":             {},
	"rate_limit_event": {},
	"controlresponse":  {},
}

var dshLineTypes = map[string]struct{}{
	"session":     {},
	"status":      {},
	"thinking":    {},
	"tool_call":   {},
	"tool_result": {},
	"final":       {},
}

var opencodeLineTypes = map[string]struct{}{
	"tool_use":        {},
	"step_start":      {},
	"step_finish":     {},
	"retry":           {},
	"background_wait": {},
}

func NewRegistry() *Registry {
	return &Registry{
		adapters: map[string]LogAdapter{
			"claude":   ClaudeAdapter{},
			"codex":    CodexAdapter{},
			"dsh":      &DshAdapter{},
			"opencode": OpencodeAdapter{},
		},
	}
}

func (r *Registry) Register(provider string, adapter LogAdapter) {
	if r.adapters == nil {
		r.adapters = map[string]LogAdapter{}
	}
	r.adapters[provider] = adapter
}

func (r *Registry) AdapterForProvider(provider string) (LogAdapter, bool) {
	adapter, ok := r.adapters[provider]
	return adapter, ok
}

// ParseLine detects the provider and parses one line with that adapter.
func (r *Registry) ParseLine(line []byte) (string, []CanonicalEvent, error) {
	provider, err := DetectProvider(line)
	if err != nil {
		return "", nil, err
	}

	adapter, ok := r.AdapterForProvider(provider)
	if !ok {
		return "", nil, fmt.Errorf("adapter not found for provider %q", provider)
	}

	events, err := adapter.Parse(line)
	if err != nil {
		return "", nil, err
	}
	return provider, events, nil
}

// DetectProvider picks the best adapter from a line's top-level "type".
func DetectProvider(line []byte) (string, error) {
	var probe struct {
		Type string          `json:"type"`
		Part json.RawMessage `json:"part"`
	}
	if err := json.Unmarshal(line, &probe); err != nil {
		return "", fmt.Errorf("parse NDJSON line: %w", err)
	}

	lineType := strings.TrimSpace(probe.Type)
	if lineType == "" {
		return "", fmt.Errorf("provider unresolved for line type: missing type")
	}

	if _, ok := codexLineTypes[lineType]; ok {
		return "codex", nil
	}
	if _, ok := claudeLineTypes[lineType]; ok {
		return "claude", nil
	}
	if _, ok := dshLineTypes[lineType]; ok {
		return "dsh", nil
	}
	if _, ok := opencodeLineTypes[lineType]; ok {
		return "opencode", nil
	}

	// dsh and opencode both emit "text": dsh carries a top-level text string,
	// opencode wraps the part in a "part" object.
	if lineType == "text" {
		if len(probe.Part) > 0 {
			return "opencode", nil
		}
		return "dsh", nil
	}
	// Only opencode emits a top-level "error" event.
	if lineType == "error" {
		return "opencode", nil
	}

	// Claude transport control responses can appear with type variants across
	// provider/runtime versions; route these variants to Claude and drop them
	// in the adapter as non-canonical noise.
	switch strings.ToLower(lineType) {
	case "controlresponse", "control_response":
		return "claude", nil
	}

	return "", fmt.Errorf("provider unresolved for line type %q", lineType)
}
