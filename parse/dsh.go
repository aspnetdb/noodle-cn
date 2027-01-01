package parse

import (
	"encoding/json"
	"strings"
)

// DshAdapter parses `dsh headless --json` run events (the dsh-headless
// json-stream projection): session, status, thinking, text, tool_call,
// tool_result, final. The terminal `final` event carries the lossless answer
// and maps to the canonical result. One adapter instance serves one session,
// so step usage can accumulate into the result event.
type DshAdapter struct {
	tokensIn  int
	tokensOut int
}

type dshLine struct {
	Type     string          `json:"type"`
	Injected json.RawMessage `json:"_ts"`
	Text     string          `json:"text"`
	Phase    string          `json:"phase"`
	Reason   json.RawMessage `json:"reason"`
	Tool     string          `json:"tool"`
	Status   string          `json:"status"`
	Result   string          `json:"result"`
	Input    json.RawMessage `json:"input"`
	Usage    *dshUsage       `json:"usage"`
}

type dshUsage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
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
			Provider:  "dsh",
			Type:      EventInit,
			Message:   "dsh session started",
			Timestamp: ts,
		}}, nil
	case "text":
		text := strings.TrimSpace(payload.Text)
		if text == "" {
			return nil, nil
		}
		return []CanonicalEvent{{
			Provider:  "dsh",
			Type:      EventAction,
			Message:   "text:" + text,
			Timestamp: ts,
		}}, nil
	case "thinking":
		text := strings.TrimSpace(payload.Text)
		if text == "" {
			return nil, nil
		}
		return []CanonicalEvent{{
			Provider:  "dsh",
			Type:      EventAction,
			Message:   "thinking:" + truncateSummary(text),
			Timestamp: ts,
		}}, nil
	case "tool_call":
		return []CanonicalEvent{{
			Provider:  "dsh",
			Type:      EventAction,
			Message:   summarizeDshToolCall(payload.Tool, payload.Input),
			Timestamp: ts,
		}}, nil
	case "tool_result":
		text := strings.TrimSpace(payload.Result)
		if payload.Status == "error" {
			return []CanonicalEvent{{
				Provider:  "dsh",
				Type:      EventError,
				Message:   "tool_result: " + truncateSummary(text),
				Timestamp: ts,
			}}, nil
		}
		if text == "" {
			return nil, nil
		}
		return []CanonicalEvent{{
			Provider:  "dsh",
			Type:      EventAction,
			Message:   "tool_result:" + truncateSummary(text),
			Timestamp: ts,
		}}, nil
	case "status":
		if payload.Usage != nil {
			a.tokensIn += payload.Usage.InputTokens
			a.tokensOut += payload.Usage.OutputTokens
		}
		switch payload.Phase {
		case "turn_start":
			return []CanonicalEvent{{
				Provider:  "dsh",
				Type:      EventAction,
				Message:   "text:turn started",
				Timestamp: ts,
			}}, nil
		case "turn_end":
			message := "text:turn ended"
			if reason := dshReasonText(payload.Reason); reason != "" {
				message += " (" + reason + ")"
			}
			return []CanonicalEvent{{
				Provider:  "dsh",
				Type:      EventAction,
				Message:   message,
				Timestamp: ts,
			}}, nil
		}
		return nil, nil
	case "final":
		return []CanonicalEvent{{
			Provider:  "dsh",
			Type:      EventResult,
			Message:   "turn complete",
			Timestamp: ts,
			TokensIn:  a.tokensIn,
			TokensOut: a.tokensOut,
		}}, nil
	default:
		return nil, nil
	}
}

// dshReasonText reads a turn_end reason: older projections emit a string,
// the current headless runtime emits {"kind":"completed"}.
func dshReasonText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strings.TrimSpace(text)
	}
	var obj struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return strings.TrimSpace(obj.Kind)
	}
	return ""
}

func summarizeDshToolCall(tool string, input json.RawMessage) string {
	tool = strings.TrimSpace(tool)
	if tool == "" {
		tool = "tool"
	}
	detail := strings.TrimSpace(string(input))
	if detail == "" || detail == "null" {
		return tool
	}
	return tool + " " + truncateSummary(detail)
}

// truncateSummary keeps canonical feed messages readable; dsh already bounds
// projected strings at 8KiB, this caps the summary shown in the event feed.
func truncateSummary(text string) string {
	const max = 500
	if len(text) <= max {
		return text
	}
	return text[:max] + "…"
}

var _ LogAdapter = (*DshAdapter)(nil)
