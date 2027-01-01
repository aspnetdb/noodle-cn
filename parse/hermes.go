package parse

import (
	"encoding/json"
	"fmt"
	"strings"
)

// HermesAdapter parses `hermes chat --format stream-json` NDJSON events
// (Hermes Agent one-shot runs). Protocol: system/init -> text deltas /
// tool_use / tool_result -> one terminal result envelope. Timestamps are
// epoch milliseconds, so canonical events rely on the injected _ts stamp.
type HermesAdapter struct{}

type hermesLine struct {
	Type      string          `json:"type"`
	Subtype   string          `json:"subtype"`
	Injected  json.RawMessage `json:"_ts"`
	Timestamp json.RawMessage `json:"timestamp"`
	Text      string          `json:"text"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	Output    string          `json:"output"`
	IsError   bool            `json:"is_error"`
	ExitCode  int             `json:"exit_code"`
	Error     string          `json:"error"`
	Tokens    json.RawMessage `json:"tokens"`
}

func (HermesAdapter) Parse(line []byte) ([]CanonicalEvent, error) {
	var payload hermesLine
	if err := json.Unmarshal(line, &payload); err != nil {
		return nil, err
	}

	ts := parseTimestamp(parseTimestampField(payload.Injected), "")
	if ts.IsZero() {
		ts = parseAnyTimestamp(payload.Timestamp)
	}
	switch payload.Type {
	case "system":
		if strings.EqualFold(strings.TrimSpace(payload.Subtype), "init") {
			return []CanonicalEvent{{
				Type:      EventInit,
				Message:   "hermes session started",
				Timestamp: ts,
			}}, nil
		}
		return nil, nil
	case "text":
		// Hermes text events are streaming deltas; the terminal result line
		// repeats the full answer, so deltas only drive the live UI ticker.
		if strings.TrimSpace(payload.Text) == "" {
			return nil, nil
		}
		return []CanonicalEvent{{
			Type:      EventDelta,
			Message:   payload.Text,
			Timestamp: ts,
		}}, nil
	case "tool_use":
		return []CanonicalEvent{{
			Type:      EventAction,
			Message:   summarizeClaudeToolUse(payload.Name, payload.Input),
			Timestamp: ts,
		}}, nil
	case "tool_result":
		if payload.IsError {
			output := strings.TrimSpace(payload.Output)
			if output == "" {
				output = "tool failed"
			}
			name := strings.TrimSpace(payload.Name)
			if name == "" {
				name = "tool"
			}
			return []CanonicalEvent{{
				Type:      EventError,
				Message:   name + ": " + truncateForEventMessage(output),
				Timestamp: ts,
			}}, nil
		}
		return nil, nil
	case "result":
		message := strings.TrimSpace(payload.Error)
		if message == "" && payload.ExitCode != 0 {
			message = fmt.Sprintf("run failed (exit %d)", payload.ExitCode)
		}
		if message != "" {
			return []CanonicalEvent{{
				Type:      EventError,
				Message:   message,
				Timestamp: ts,
			}}, nil
		}
		event := CanonicalEvent{
			Type:      EventResult,
			Message:   "turn complete",
			Timestamp: ts,
		}
		event.TokensIn, event.TokensOut = extractHermesTokens(payload.Tokens)
		return []CanonicalEvent{event}, nil
	default:
		return nil, nil
	}
}

// extractHermesTokens reads the {input, output} token counts from the
// terminal result envelope.
func extractHermesTokens(raw json.RawMessage) (int, int) {
	if len(raw) == 0 {
		return 0, 0
	}
	var tokens struct {
		Input  int `json:"input"`
		Output int `json:"output"`
	}
	if err := json.Unmarshal(raw, &tokens); err != nil {
		return 0, 0
	}
	return tokens.Input, tokens.Output
}
