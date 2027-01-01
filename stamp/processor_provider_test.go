package stamp

import (
	"testing"
	"time"

	"github.com/poteto/noodle/parse"
)

func TestProcessLineProviderOverrideRoutesToAdapter(t *testing.T) {
	processor := NewProcessor()
	processor.Provider = "dsh"
	processor.Now = func() time.Time {
		return time.Date(2026, 2, 22, 17, 0, 0, 0, time.UTC)
	}

	// A structurally ambiguous "text" line still parses via the dsh adapter
	// when the session provider is known.
	_, events, err := processor.ProcessLine([]byte(`{"type":"text","text":"OK"}`))
	if err != nil {
		t.Fatalf("process line: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("event count mismatch: got %d want 1", len(events))
	}
	if events[0].Provider != "dsh" {
		t.Fatalf("provider mismatch: got %q want dsh", events[0].Provider)
	}
	if events[0].Type != parse.EventAction || events[0].Message != "text:OK" {
		t.Fatalf("unexpected event: %#v", events[0])
	}
}

func TestProcessLineUnknownProviderFallsBackToDetection(t *testing.T) {
	processor := NewProcessor()
	processor.Provider = "mystery"
	processor.Now = func() time.Time {
		return time.Date(2026, 2, 22, 17, 0, 0, 0, time.UTC)
	}

	_, events, err := processor.ProcessLine([]byte(`{"type":"final","text":"OK"}`))
	if err != nil {
		t.Fatalf("process line: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("event count mismatch: got %d want 1", len(events))
	}
	if events[0].Provider != "dsh" {
		t.Fatalf("provider mismatch: got %q want dsh", events[0].Provider)
	}
	if events[0].Type != parse.EventComplete {
		t.Fatalf("unexpected event: %#v", events[0])
	}
}

func TestProcessLineHermesResultCarriesTokens(t *testing.T) {
	processor := NewProcessor()
	processor.Provider = "hermes"
	processor.Now = func() time.Time {
		return time.Date(2026, 2, 22, 17, 0, 0, 0, time.UTC)
	}

	line := []byte(`{"type": "result", "session_id": "local-1", "exit_code": 0, "text": "OK", "tokens": {"input": 10, "output": 4}}`)
	_, events, err := processor.ProcessLine(line)
	if err != nil {
		t.Fatalf("process line: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("event count mismatch: got %d want 1", len(events))
	}
	if events[0].Type != parse.EventResult {
		t.Fatalf("type mismatch: got %q want %q", events[0].Type, parse.EventResult)
	}
	if events[0].TokensIn != 10 || events[0].TokensOut != 4 {
		t.Fatalf("tokens mismatch: %#v", events[0])
	}
}
