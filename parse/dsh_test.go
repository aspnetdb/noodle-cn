package parse

import (
	"strings"
	"testing"
)

func TestDshAdapterSessionInit(t *testing.T) {
	adapter := &DshAdapter{}
	events, err := adapter.Parse([]byte(`{"type":"session","sessionId":"s-1","cwd":"/tmp/wt","_ts":"2026-03-01T10:00:00Z"}`))
	if err != nil {
		t.Fatalf("parse session: %v", err)
	}
	if len(events) != 1 || events[0].Type != EventInit {
		t.Fatalf("session event not mapped to init: %+v", events)
	}
}

func TestDshAdapterTextAndTools(t *testing.T) {
	adapter := &DshAdapter{}
	cases := []struct {
		line     string
		wantType EventType
		contains string
	}{
		{`{"type":"text","text":"done task=a"}`, EventAction, "text:done task=a"},
		{`{"type":"thinking","text":"considering options"}`, EventAction, "thinking:"},
		{`{"type":"tool_call","callId":"c1","tool":"bash","input":{"command":"ls"}}`, EventAction, "$ ls"},
		{`{"type":"tool_result","callId":"c1","status":"error","result":"boom"}`, EventError, "boom"},
	}
	for _, tc := range cases {
		events, err := adapter.Parse([]byte(tc.line))
		if err != nil {
			t.Fatalf("parse %s: %v", tc.line, err)
		}
		if len(events) != 1 {
			t.Fatalf("expected one event for %s, got %+v", tc.line, events)
		}
		if events[0].Type != tc.wantType {
			t.Fatalf("type mismatch for %s: got %s want %s", tc.line, events[0].Type, tc.wantType)
		}
		if !strings.Contains(events[0].Message, tc.contains) {
			t.Fatalf("message %q missing %q", events[0].Message, tc.contains)
		}
	}
}

func TestDshAdapterTurnEndCarriesAccumulatedUsage(t *testing.T) {
	adapter := &DshAdapter{}
	lines := []string{
		`{"type":"status","phase":"step_end","turn":1,"step":1,"usage":{"inputTokens":10,"outputTokens":5}}`,
		`{"type":"status","phase":"step_end","turn":1,"step":2,"usage":{"inputTokens":20,"outputTokens":7}}`,
		`{"type":"status","phase":"turn_end","turn":1,"reason":{"kind":"completed"}}`,
	}
	var last []CanonicalEvent
	for _, line := range lines {
		events, err := adapter.Parse([]byte(line))
		if err != nil {
			t.Fatalf("parse %s: %v", line, err)
		}
		last = events
	}
	if len(last) != 1 || last[0].Type != EventResult {
		t.Fatalf("turn_end event not mapped to result: %+v", last)
	}
	if last[0].TokensIn != 30 || last[0].TokensOut != 12 {
		t.Fatalf("usage not accumulated: in=%d out=%d", last[0].TokensIn, last[0].TokensOut)
	}

	finalEvents, err := adapter.Parse([]byte(`{"type":"final","text":"the answer"}`))
	if err != nil {
		t.Fatalf("parse final: %v", err)
	}
	if len(finalEvents) != 1 || finalEvents[0].Type != EventComplete {
		t.Fatalf("final event not mapped to complete: %+v", finalEvents)
	}
}

func TestDshAdapterTurnEndReasonShapes(t *testing.T) {
	adapter := &DshAdapter{}
	for _, tc := range []struct {
		line     string
		wantType EventType
		want     string
	}{
		{`{"type":"status","phase":"turn_end","turn":1,"reason":"stop"}`, EventResult, "turn complete"},
		{`{"type":"status","phase":"turn_end","turn":1,"reason":{"kind":"completed"}}`, EventResult, "turn complete"},
		{`{"type":"status","phase":"turn_end","turn":1}`, EventResult, "turn complete"},
		{`{"type":"status","phase":"turn_end","turn":1,"reason":{"kind":"aborted"}}`, EventError, "turn ended: aborted"},
	} {
		events, err := adapter.Parse([]byte(tc.line))
		if err != nil {
			t.Fatalf("parse %s: %v", tc.line, err)
		}
		if len(events) != 1 || events[0].Type != tc.wantType || events[0].Message != tc.want {
			t.Fatalf("reason shape mismatch for %s: got %+v want %s %q", tc.line, events, tc.wantType, tc.want)
		}
	}
}

func TestDshDetectionAndRegistry(t *testing.T) {
	registry := NewRegistry()
	lines := []string{
		`{"type":"session","sessionId":"s"}`,
		`{"type":"text","text":"hello"}`,
		`{"type":"final","text":"bye"}`,
	}
	for _, line := range lines {
		provider, _, err := registry.ParseLine([]byte(line))
		if err != nil {
			t.Fatalf("parse line %s: %v", line, err)
		}
		if provider != "dsh" {
			t.Fatalf("provider mismatch for %s: got %q", line, provider)
		}
	}
}
