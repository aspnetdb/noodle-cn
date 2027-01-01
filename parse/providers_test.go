package parse

import "testing"

func TestDetectProviderDisambiguatesSharedLineTypes(t *testing.T) {
	cases := []struct {
		name string
		line string
		want string
	}{
		{"opencode message_start", `{"type":"message_start","timestamp":1,"sessionID":"s"}`, "opencode"},
		{"opencode step_finish", `{"type":"step_finish","timestamp":1,"sessionID":"s","part":{"type":"step-finish"}}`, "opencode"},
		{"opencode text with part", `{"type":"text","timestamp":1,"sessionID":"s","part":{"type":"text","text":"hi"}}`, "opencode"},
		{"opencode tool_use with part", `{"type":"tool_use","timestamp":1,"part":{"type":"tool","tool":"bash"}}`, "opencode"},
		{"opencode error", `{"type":"error","timestamp":1,"error":{"message":"boom"}}`, "opencode"},
		{"dsh session", `{"type":"session","sessionId":"s","cwd":"/tmp"}`, "dsh"},
		{"dsh status", `{"type":"status","phase":"turn_start","turn":1}`, "dsh"},
		{"dsh thinking", `{"type":"thinking","text":"hmm"}`, "dsh"},
		{"dsh tool_call", `{"type":"tool_call","callId":"c1","tool":"bash"}`, "dsh"},
		{"dsh tool_result with callId", `{"type":"tool_result","callId":"c1","status":"completed"}`, "dsh"},
		{"dsh text without timestamp", `{"type":"text","text":"OK"}`, "dsh"},
		{"dsh final", `{"type":"final","text":"OK"}`, "dsh"},
		{"hermes system init", `{"type":"system","subtype":"init","model":"","session_id":"","timestamp":1}`, "hermes"},
		{"hermes text with timestamp", `{"type":"text","text":"OK","timestamp":1}`, "hermes"},
		{"hermes tool_use with name", `{"type":"tool_use","name":"bash"}`, "hermes"},
		{"hermes tool_result without callId", `{"type":"tool_result","name":"bash","output":"ok"}`, "hermes"},
		{"hermes result with exit code", `{"type":"result","exit_code":0,"text":"OK","tokens":{"input":1,"output":2}}`, "hermes"},
		{"claude system init with tools", `{"type":"system","subtype":"init","tools":["Bash"],"session_id":"s"}`, "claude"},
		{"claude assistant", `{"type":"assistant","message":{"role":"assistant"}}`, "claude"},
		{"claude result", `{"type":"result","subtype":"success","total_cost_usd":0.1}`, "claude"},
		{"claude control response snake case", `{"type":"control_response","response":{}}`, "claude"},
		{"codex event_msg", `{"type":"event_msg","msg":{"type":"agent_message"}}`, "codex"},
		{"codex thread.started", `{"type":"thread.started"}`, "codex"},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			got, err := DetectProvider([]byte(testCase.line))
			if err != nil {
				t.Fatalf("detect provider: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("provider mismatch: got %q want %q", got, testCase.want)
			}
		})
	}
}

func TestDetectProviderRejectsUnknownLineType(t *testing.T) {
	if _, err := DetectProvider([]byte(`{"type":"totally_unknown"}`)); err == nil {
		t.Fatal("expected error for unknown line type")
	}
	if _, err := DetectProvider([]byte(`{"payload":"no type field"}`)); err == nil {
		t.Fatal("expected error for missing type field")
	}
}

func TestRegistryParseLineForProviderBypassesDetection(t *testing.T) {
	registry := NewRegistry()

	// The structurally ambiguous dsh text line parses via the dsh adapter
	// when the provider is known.
	provider, events, err := registry.ParseLineForProvider("dsh", []byte(`{"type":"text","text":"OK"}`))
	if err != nil {
		t.Fatalf("parse line for provider: %v", err)
	}
	if provider != "dsh" {
		t.Fatalf("provider mismatch: got %q want dsh", provider)
	}
	if len(events) != 1 || events[0].Type != EventAction || events[0].Message != "text:OK" {
		t.Fatalf("unexpected events: %#v", events)
	}

	// Providers without a registered adapter fall back to auto-detection.
	provider, events, err = registry.ParseLineForProvider("mystery", []byte(`{"type":"final","text":"OK"}`))
	if err != nil {
		t.Fatalf("parse line for unknown provider: %v", err)
	}
	if provider != "dsh" {
		t.Fatalf("fallback provider mismatch: got %q want dsh", provider)
	}
	if len(events) != 1 || events[0].Type != EventComplete {
		t.Fatalf("unexpected fallback events: %#v", events)
	}
}

func TestNewRegistryRegistersExtendedProviders(t *testing.T) {
	registry := NewRegistry()
	for _, provider := range []string{"claude", "codex", "opencode", "dsh", "hermes"} {
		if _, ok := registry.AdapterForProvider(provider); !ok {
			t.Fatalf("adapter missing for provider %q", provider)
		}
	}
}

func TestOpencodeStepFinishTerminalReason(t *testing.T) {
	a := &OpencodeAdapter{}

	intermediate := `{"type":"step_finish","timestamp":1798798537339,"sessionID":"s","part":{"type":"step-finish","reason":"tool-calls","cost":0.01,"tokens":{"input":10,"output":5}}}`
	events, err := a.Parse([]byte(intermediate))
	if err != nil {
		t.Fatalf("parse intermediate step_finish: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("intermediate step_finish must not emit events, got %#v", events)
	}

	terminal := `{"type":"step_finish","timestamp":1798798537339,"sessionID":"s","part":{"type":"step-finish","reason":"stop","cost":0.02,"tokens":{"input":20,"output":8}}}`
	events, err = a.Parse([]byte(terminal))
	if err != nil {
		t.Fatalf("parse terminal step_finish: %v", err)
	}
	if len(events) != 1 || events[0].Type != EventResult || events[0].TokensIn != 20 || events[0].TokensOut != 8 {
		t.Fatalf("terminal step_finish must emit a Result event, got %#v", events)
	}
}
