package parse

import (
	"encoding/json"
	"fmt"
	"strings"
)

// OpencodeAdapter parses `opencode run --format json` NDJSON events.
// Each line carries {"type": <event>, "timestamp": <epoch ms>, "sessionID": ..., "part": {...}}
// with the payload nested under "part" (except error/retry lines).
// OpencodeAdapter is stateful: real `opencode run --format json` streams open
// with step_start (no message_start), so the first step_start is mapped to the
// canonical init event and later ones are progress noise. Instances are created
// per session via parse.NewRegistry, so the state never mixes sessions.
type OpencodeAdapter struct {
	sawInit bool
}

type opencodeLine struct {
	Type      string          `json:"type"`
	Injected  json.RawMessage `json:"_ts"`
	Timestamp json.RawMessage `json:"timestamp"`
	Part      json.RawMessage `json:"part"`
	Error     json.RawMessage `json:"error"`
	Attempt   int             `json:"attempt"`
}

type opencodePart struct {
	Type   string             `json:"type"`
	Text   string             `json:"text"`
	Tool   string             `json:"tool"`
	Reason string             `json:"reason"`
	Cost   float64            `json:"cost"`
	Tokens *opencodeTokens    `json:"tokens"`
	State  *opencodeToolState `json:"state"`
	Time   *opencodePartTime  `json:"time"`
}

type opencodeTokens struct {
	Input  int `json:"input"`
	Output int `json:"output"`
}

type opencodeToolState struct {
	Status string          `json:"status"`
	Input  json.RawMessage `json:"input"`
	Output string          `json:"output"`
	Error  string          `json:"error"`
	Title  string          `json:"title"`
}

type opencodePartTime struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

func (a *OpencodeAdapter) Parse(line []byte) ([]CanonicalEvent, error) {
	var payload opencodeLine
	if err := json.Unmarshal(line, &payload); err != nil {
		return nil, err
	}

	ts := parseTimestamp(parseTimestampField(payload.Injected), "")
	if ts.IsZero() {
		ts = parseAnyTimestamp(payload.Timestamp)
	}
	switch payload.Type {
	case "step_start":
		if a.sawInit {
			return nil, nil
		}
		a.sawInit = true
		return []CanonicalEvent{{
			Type:      EventInit,
			Message:   "opencode session started",
			Timestamp: ts,
		}}, nil
	case "message_start":
		a.sawInit = true
		return []CanonicalEvent{{
			Type:      EventInit,
			Message:   "opencode session started",
			Timestamp: ts,
		}}, nil
	case "text":
		part := decodeOpencodePart(payload.Part)
		// Text parts stream as they grow; only the finalized part (time.end
		// set) carries the committed text, mirroring the claude adapter which
		// emits one action per committed assistant text block.
		if part == nil || part.Time == nil || part.Time.End == 0 {
			return nil, nil
		}
		text := strings.TrimSpace(part.Text)
		if text == "" {
			return nil, nil
		}
		return []CanonicalEvent{{
			Type:      EventAction,
			Message:   "text:" + text,
			Timestamp: ts,
		}}, nil
	case "tool_use":
		part := decodeOpencodePart(payload.Part)
		if part == nil || part.State == nil {
			return nil, nil
		}
		switch part.State.Status {
		case "completed":
			return []CanonicalEvent{{
				Type:      EventAction,
				Message:   summarizeClaudeToolUse(part.Tool, part.State.Input),
				Timestamp: ts,
			}}, nil
		case "error":
			message := strings.TrimSpace(part.State.Error)
			if message == "" {
				message = "tool failed"
			}
			return []CanonicalEvent{{
				Type:      EventError,
				Message:   strings.TrimSpace(part.Tool + ": " + message),
				Timestamp: ts,
			}}, nil
		default:
			// pending/running states are intermediate updates.
			return nil, nil
		}
	case "step_finish":
		part := decodeOpencodePart(payload.Part)
		if part != nil && strings.EqualFold(strings.TrimSpace(part.Reason), "tool-calls") {
			// Intermediate step: the agent will continue with tool results.
			// Emitting a Result here would mark the session terminal and the
			// meta-repair watchdog would kill the still-running process.
			return nil, nil
		}
		event := CanonicalEvent{
			Type:      EventResult,
			Message:   "step complete",
			Timestamp: ts,
		}
		if part != nil {
			event.CostUSD = part.Cost
			if part.Tokens != nil {
				event.TokensIn = part.Tokens.Input
				event.TokensOut = part.Tokens.Output
			}
		}
		return []CanonicalEvent{event}, nil
	case "error":
		message := extractFlexibleMessage(payload.Error)
		if message == "" {
			message = "opencode run failed"
		}
		return []CanonicalEvent{{
			Type:      EventError,
			Message:   message,
			Timestamp: ts,
		}}, nil
	case "retry":
		message := extractFlexibleMessage(payload.Error)
		return []CanonicalEvent{{
			Type:      EventAction,
			Message:   fmt.Sprintf("text:retrying (attempt %d): %s", payload.Attempt, message),
			Timestamp: ts,
		}}, nil
	default:
		// step_start, reasoning, background_wait and any future event types
		// are stamped raw but carry no canonical activity.
		return nil, nil
	}
}

func decodeOpencodePart(raw json.RawMessage) *opencodePart {
	if len(raw) == 0 {
		return nil
	}
	var part opencodePart
	if err := json.Unmarshal(raw, &part); err != nil {
		return nil
	}
	return &part
}
