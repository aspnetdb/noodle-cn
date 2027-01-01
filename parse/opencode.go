package parse

import (
	"encoding/json"
	"strings"
	"time"
)

// OpencodeAdapter parses `opencode run --format json` events: step_start,
// text, reasoning, tool_use, step_finish, retry, background_wait, error.
// opencode run has no terminal result event — the process exit code closes
// the session (see sessionBase.completeOnCleanExit).
type OpencodeAdapter struct{}

type opencodeLine struct {
	Type      string          `json:"type"`
	Injected  json.RawMessage `json:"_ts"`
	Timestamp json.RawMessage `json:"timestamp"`
	Part      json.RawMessage `json:"part"`
	Error     json.RawMessage `json:"error"`
	Attempt   int             `json:"attempt"`
	Jobs      json.RawMessage `json:"jobs"`
}

type opencodePart struct {
	Type   string          `json:"type"`
	Text   string          `json:"text"`
	Tool   string          `json:"tool"`
	Reason string          `json:"reason"`
	Cost   float64         `json:"cost"`
	State  json.RawMessage `json:"state"`
	Tokens *opencodeTokens `json:"tokens"`
}

type opencodeTokens struct {
	Input  int `json:"input"`
	Output int `json:"output"`
}

type opencodeToolState struct {
	Status string `json:"status"`
	Output string `json:"output"`
	Error  string `json:"error"`
}

type opencodeError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

func (OpencodeAdapter) Parse(line []byte) ([]CanonicalEvent, error) {
	var payload opencodeLine
	if err := json.Unmarshal(line, &payload); err != nil {
		return nil, err
	}

	ts := parseTimestamp(parseTimestampField(payload.Injected), parseOpencodeEpoch(payload.Timestamp))
	switch payload.Type {
	case "step_start":
		return []CanonicalEvent{{
			Provider:  "opencode",
			Type:      EventInit,
			Message:   "opencode session started",
			Timestamp: ts,
		}}, nil
	case "text", "reasoning":
		var part opencodePart
		if err := json.Unmarshal(payload.Part, &part); err != nil {
			return nil, nil
		}
		text := strings.TrimSpace(part.Text)
		if text == "" {
			return nil, nil
		}
		prefix := "text:"
		if payload.Type == "reasoning" {
			prefix = "thinking:"
		}
		return []CanonicalEvent{{
			Provider:  "opencode",
			Type:      EventAction,
			Message:   prefix + truncateSummary(text),
			Timestamp: ts,
		}}, nil
	case "tool_use":
		return parseOpencodeToolUse(payload.Part, ts)
	case "step_finish":
		var part opencodePart
		if err := json.Unmarshal(payload.Part, &part); err != nil {
			return nil, nil
		}
		event := CanonicalEvent{
			Provider:  "opencode",
			Type:      EventAction,
			Message:   "text:step finished",
			Timestamp: ts,
			CostUSD:   part.Cost,
		}
		if strings.TrimSpace(part.Reason) != "" {
			event.Message += " (" + part.Reason + ")"
		}
		if part.Tokens != nil {
			event.TokensIn = part.Tokens.Input
			event.TokensOut = part.Tokens.Output
		}
		return []CanonicalEvent{event}, nil
	case "error":
		var detail opencodeError
		_ = json.Unmarshal(payload.Error, &detail)
		message := strings.TrimSpace(detail.Message)
		if message == "" {
			message = "opencode run failed"
		}
		return []CanonicalEvent{{
			Provider:  "opencode",
			Type:      EventError,
			Message:   message,
			Timestamp: ts,
		}}, nil
	case "retry":
		var detail opencodeError
		_ = json.Unmarshal(payload.Error, &detail)
		return []CanonicalEvent{{
			Provider:  "opencode",
			Type:      EventAction,
			Message:   "text:retrying: " + truncateSummary(detail.Message),
			Timestamp: ts,
		}}, nil
	case "background_wait":
		var jobs []json.RawMessage
		_ = json.Unmarshal(payload.Jobs, &jobs)
		return []CanonicalEvent{{
			Provider:  "opencode",
			Type:      EventAction,
			Message:   "text:waiting for background jobs",
			Timestamp: ts,
		}}, nil
	default:
		return nil, nil
	}
}

func parseOpencodeToolUse(raw json.RawMessage, ts time.Time) ([]CanonicalEvent, error) {
	var part opencodePart
	if err := json.Unmarshal(raw, &part); err != nil {
		return nil, nil
	}
	var state opencodeToolState
	_ = json.Unmarshal(part.State, &state)
	tool := strings.TrimSpace(part.Tool)
	if tool == "" {
		tool = "tool"
	}
	if state.Status == "error" {
		return []CanonicalEvent{{
			Provider:  "opencode",
			Type:      EventError,
			Message:   tool + ": " + truncateSummary(state.Error),
			Timestamp: ts,
		}}, nil
	}
	message := tool
	if output := strings.TrimSpace(state.Output); output != "" {
		message += " " + truncateSummary(output)
	}
	return []CanonicalEvent{{
		Provider:  "opencode",
		Type:      EventAction,
		Message:   message,
		Timestamp: ts,
	}}, nil
}

// parseOpencodeEpoch reads opencode's numeric millisecond timestamps.
func parseOpencodeEpoch(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var ms int64
	if err := json.Unmarshal(raw, &ms); err != nil || ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
}

var _ LogAdapter = OpencodeAdapter{}
