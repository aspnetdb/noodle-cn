package parse

import (
	"encoding/json"
	"strings"
)

// DshAdapter parses `dsh headless --json` NDJSON run events
// (DeepSeek Harness one-shot profile). Event types: session, status
// (phase: turn_start/step_start/step_end/turn_end), thinking, text,
// tool_call, tool_result, final.
//
// The adapter is stateful: dsh reports token usage on step_end lines while
// the terminal turn_end line carries none, so usage is accumulated across
// steps and attached to the turn_end result event. Adapter instances are
// created per session (each stamp.Processor builds its own parse.Registry),
// so the accumulation never mixes sessions.
type DshAdapter struct {
	tokensIn  int
	tokensOut int
}

type dshLine struct {
	Type     string          `json:"type"`
	Injected json.RawMessage `json:"_ts"`
	Phase    string          `json:"phase"`
	Text     string          `json:"text"`
	Tool     string          `json:"tool"`
	CallID   string          `json:"callId"`
	Input    json.RawMessage `json:"input"`
	Result   string          `json:"result"`
	Status   string          `json:"status"`
	Usage    json.RawMessage `json:"usage"`
	Reason   json.RawMessage `json:"reason"`
}

func (a *DshAdapter) Parse(line []byte) ([]CanonicalEvent, error) {
	var payload dshLine
	if err := json.Unmarshal(line, &payload); err != nil {
		return nil, err
	}

	ts := parseTimestamp(parseTimestampField(payload.Injected), "")
	switch payload.Type {
	case "session":
		return []CanonicalEvent{{
			Type:      EventInit,
			Message:   "dsh session started",
			Timestamp: ts,
		}}, nil
	case "status":
		switch payload.Phase {
		case "turn_end":
			kind := extractStringField(payload.Reason, "kind")
			if kind == "" {
				// Tolerate a plain-string reason ("stop") in addition to the
				// object shape ({"kind":"completed"}) seen in live streams.
				var plain string
				if err := json.Unmarshal(payload.Reason, &plain); err == nil {
					kind = strings.TrimSpace(plain)
				}
			}
			if strings.EqualFold(kind, "stop") || strings.EqualFold(kind, "end_turn") {
				kind = "completed"
			}
			if kind == "" || kind == "completed" {
				event := CanonicalEvent{
					Type:      EventResult,
					Message:   "turn complete",
					Timestamp: ts,
				}
				in, out := extractDshUsage(payload.Usage)
				a.tokensIn += in
				a.tokensOut += out
				event.TokensIn, event.TokensOut = a.tokensIn, a.tokensOut
				return []CanonicalEvent{event}, nil
			}
			return []CanonicalEvent{{
				Type:      EventError,
				Message:   "turn ended: " + kind,
				Timestamp: ts,
			}}, nil
		case "step_end":
			// dsh reports token usage per step; the terminal turn_end line
			// carries none, so accumulate here and attach at turn_end.
			in, out := extractDshUsage(payload.Usage)
			a.tokensIn += in
			a.tokensOut += out
			return nil, nil
		default:
			// turn_start/step_start are progress markers.
			return nil, nil
		}
	case "text":
		text := strings.TrimSpace(payload.Text)
		if text == "" {
			return nil, nil
		}
		return []CanonicalEvent{{
			Type:      EventAction,
			Message:   "text:" + text,
			Timestamp: ts,
		}}, nil
	case "tool_call":
		return []CanonicalEvent{{
			Type:      EventAction,
			Message:   summarizeClaudeToolUse(payload.Tool, payload.Input),
			Timestamp: ts,
		}}, nil
	case "tool_result":
		if strings.EqualFold(strings.TrimSpace(payload.Status), "error") {
			result := strings.TrimSpace(payload.Result)
			if result == "" {
				result = "tool failed"
			}
			tool := strings.TrimSpace(payload.Tool)
			if tool == "" {
				tool = "tool"
			}
			return []CanonicalEvent{{
				Type:      EventError,
				Message:   tool + ": " + truncateForEventMessage(result),
				Timestamp: ts,
			}}, nil
		}
		return nil, nil
	case "final":
		return []CanonicalEvent{{
			Type:      EventComplete,
			Message:   "run complete",
			Timestamp: ts,
		}}, nil
	case "thinking":
		text := strings.TrimSpace(payload.Text)
		if text == "" {
			return nil, nil
		}
		return []CanonicalEvent{{
			Type:      EventAction,
			Message:   "thinking:" + truncateForEventMessage(text),
			Timestamp: ts,
		}}, nil
	default:
		// Unknown types carry no canonical activity.
		return nil, nil
	}
}

// extractDshUsage reads the {inputTokens, outputTokens} usage object that
// dsh attaches to step_end/turn_end status events.
func extractDshUsage(raw json.RawMessage) (int, int) {
	if len(raw) == 0 {
		return 0, 0
	}
	var usage struct {
		InputTokens  int `json:"inputTokens"`
		OutputTokens int `json:"outputTokens"`
	}
	if err := json.Unmarshal(raw, &usage); err != nil {
		return 0, 0
	}
	return usage.InputTokens, usage.OutputTokens
}

// truncateForEventMessage caps long tool output so one canonical event stays
// readable in the UI and event log.
func truncateForEventMessage(text string) string {
	const limit = 2000
	if len(text) <= limit {
		return text
	}
	return text[:limit] + "..."
}
