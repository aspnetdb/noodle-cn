package parse

import (
	"strings"
	"testing"
)

func TestOpencodeAdapterLifecycle(t *testing.T) {
	adapter := &OpencodeAdapter{}
	cases := []struct {
		line     string
		wantType EventType
		contains string
	}{
		{`{"type":"step_start","timestamp":1772000000000,"sessionID":"ses_1","part":{"type":"step-start"}}`, EventInit, "opencode"},
		{`{"type":"text","timestamp":1772000000001,"sessionID":"ses_1","part":{"type":"text","text":"working on it","time":{"start":1772000000000,"end":1772000000001}}}`, EventAction, "text:working on it"},
		{`{"type":"tool_use","timestamp":1772000000002,"sessionID":"ses_1","part":{"type":"tool","tool":"bash","state":{"status":"completed","output":"ok"}}}`, EventAction, "bash"},
		{`{"type":"tool_use","timestamp":1772000000003,"sessionID":"ses_1","part":{"type":"tool","tool":"bash","state":{"status":"error","error":"exit 1"}}}`, EventError, "exit 1"},
		{`{"type":"error","timestamp":1772000000004,"sessionID":"ses_1","error":{"type":"unknown","message":"run failed"}}`, EventError, "run failed"},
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

func TestOpencodeStepFinishCostAndTokens(t *testing.T) {
	adapter := &OpencodeAdapter{}
	line := `{"type":"step_finish","timestamp":1772000000005,"sessionID":"ses_1","part":{"type":"step-finish","reason":"stop","cost":0.02,"tokens":{"input":100,"output":40}}}`
	events, err := adapter.Parse([]byte(line))
	if err != nil {
		t.Fatalf("parse step_finish: %v", err)
	}
	if len(events) != 1 || events[0].Type != EventResult {
		t.Fatalf("terminal step_finish not mapped to result: %+v", events)
	}
	if events[0].CostUSD != 0.02 || events[0].TokensIn != 100 || events[0].TokensOut != 40 {
		t.Fatalf("cost/tokens not carried: %+v", events[0])
	}
	if events[0].Timestamp.IsZero() {
		t.Fatal("epoch millisecond timestamp not parsed")
	}
}

func TestOpencodeDetectionDisambiguatesText(t *testing.T) {
	registry := NewRegistry()
	provider, _, err := registry.ParseLine([]byte(`{"type":"text","timestamp":1,"sessionID":"s","part":{"type":"text","text":"hi"}}`))
	if err != nil {
		t.Fatalf("parse opencode text: %v", err)
	}
	if provider != "opencode" {
		t.Fatalf("opencode text misdetected as %q", provider)
	}
	provider, _, err = registry.ParseLine([]byte(`{"type":"text","text":"hi"}`))
	if err != nil {
		t.Fatalf("parse dsh text: %v", err)
	}
	if provider != "dsh" {
		t.Fatalf("dsh text misdetected as %q", provider)
	}
}
