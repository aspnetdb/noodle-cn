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

// opencodeLineTypes are `opencode run --format json` event types that no
// other provider emits at the top level.
var opencodeLineTypes = map[string]struct{}{
	"message_start":   {},
	"step_start":      {},
	"step_finish":     {},
	"background_wait": {},
	"retry":           {},
}

// dshLineTypes are `dsh headless --json` event types that no other provider
// emits at the top level.
var dshLineTypes = map[string]struct{}{
	"session":   {},
	"status":    {},
	"thinking":  {},
	"tool_call": {},
	"final":     {},
}

func NewRegistry() *Registry {
	return &Registry{
		adapters: map[string]LogAdapter{
			"claude":   ClaudeAdapter{},
			"codex":    CodexAdapter{},
			"opencode": &OpencodeAdapter{},
			"dsh":      &DshAdapter{},
			"hermes":   HermesAdapter{},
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

// ParseLineForProvider parses one line with the adapter for a known provider,
// skipping content-based detection. Providers without a registered adapter
// fall back to auto-detection.
func (r *Registry) ParseLineForProvider(provider string, line []byte) (string, []CanonicalEvent, error) {
	key := strings.ToLower(strings.TrimSpace(provider))
	if adapter, ok := r.adapters[key]; ok {
		events, err := adapter.Parse(line)
		if err != nil {
			return "", nil, err
		}
		return key, events, nil
	}
	return r.ParseLine(line)
}

// DetectProvider picks the best adapter from a line's top-level "type",
// using structural probes to disambiguate types shared between providers
// (e.g. "text" appears in opencode, dsh, and hermes streams).
func DetectProvider(line []byte) (string, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(line, &fields); err != nil {
		return "", fmt.Errorf("parse NDJSON line: %w", err)
	}

	lineType := strings.TrimSpace(decodeStringField(fields["type"]))
	if lineType == "" {
		return "", fmt.Errorf("provider unresolved for line type: missing type")
	}

	if _, ok := codexLineTypes[lineType]; ok {
		return "codex", nil
	}
	if _, ok := opencodeLineTypes[lineType]; ok {
		return "opencode", nil
	}
	if _, ok := dshLineTypes[lineType]; ok {
		return "dsh", nil
	}

	// Structurally ambiguous types shared across providers.
	_, hasPart := fields["part"]
	if hasPart {
		return "opencode", nil
	}
	switch lineType {
	case "system":
		// Claude system/init lines carry tool inventory; hermes init lines
		// carry only model/session_id plus an epoch-ms timestamp.
		if _, ok := fields["tools"]; ok {
			return "claude", nil
		}
		if _, ok := fields["timestamp"]; ok {
			return "hermes", nil
		}
		return "claude", nil
	case "tool_use":
		// opencode tool_use lines carry a "part" envelope (handled above);
		// hermes tool_use lines carry "name".
		return "hermes", nil
	case "tool_result":
		if _, ok := fields["callId"]; ok {
			return "dsh", nil
		}
		return "hermes", nil
	case "text":
		if _, ok := fields["timestamp"]; ok {
			return "hermes", nil
		}
		return "dsh", nil
	case "result":
		if _, ok := fields["exit_code"]; ok {
			return "hermes", nil
		}
		if _, ok := fields["tokens"]; ok {
			return "hermes", nil
		}
		return "claude", nil
	case "error":
		return "opencode", nil
	}

	if _, ok := claudeLineTypes[lineType]; ok {
		return "claude", nil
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

func decodeStringField(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return value
}
