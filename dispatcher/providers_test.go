package dispatcher

import (
	"strings"
	"testing"
)

func TestDshBaseArgs(t *testing.T) {
	args := dshBaseArgs()
	want := []string{"headless", "--json", "-"}
	if len(args) != len(want) {
		t.Fatalf("args length mismatch: got %v want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args mismatch: got %v want %v", args, want)
		}
	}
}

func TestOpencodeBaseArgs(t *testing.T) {
	args := opencodeBaseArgs(DispatchRequest{})
	if strings.Join(args, " ") != "run --format json --auto" {
		t.Fatalf("unexpected base args: %v", args)
	}
	args = opencodeBaseArgs(DispatchRequest{Model: "anthropic/claude-sonnet-4-5"})
	if strings.Join(args, " ") != "run --format json --auto --model anthropic/claude-sonnet-4-5" {
		t.Fatalf("unexpected args with model: %v", args)
	}
}

func TestComposePromptsInlinesSkillsForDshAndOpencode(t *testing.T) {
	for _, provider := range []string{"dsh", "opencode"} {
		systemPrompt, finalPrompt := composePrompts(provider, "do the task", "PREAMBLE", "SKILL TEXT")
		if systemPrompt != "" {
			t.Fatalf("%s: system prompt channel not used, got %q", provider, systemPrompt)
		}
		if !strings.Contains(finalPrompt, "do the task") ||
			!strings.Contains(finalPrompt, "PREAMBLE") ||
			!strings.Contains(finalPrompt, "SKILL TEXT") {
			t.Fatalf("%s: prompt missing inline sections: %q", provider, finalPrompt)
		}
	}
}

func TestDispatchRequiresModel(t *testing.T) {
	for _, provider := range []string{"claude", "codex"} {
		if !dispatchRequiresModel(provider) {
			t.Fatalf("%s should require a model", provider)
		}
	}
	for _, provider := range []string{"dsh", "opencode"} {
		if dispatchRequiresModel(provider) {
			t.Fatalf("%s should not require a model", provider)
		}
	}
}

func TestValidateAllowsEmptyModelForDshAndOpencode(t *testing.T) {
	for _, provider := range []string{"dsh", "opencode"} {
		req := DispatchRequest{Name: "s", Prompt: "p", Provider: provider, WorktreePath: "/tmp/wt"}
		if err := req.Validate(); err != nil {
			t.Fatalf("%s: validate with empty model: %v", provider, err)
		}
	}
	req := DispatchRequest{Name: "s", Prompt: "p", Provider: "claude", WorktreePath: "/tmp/wt"}
	if err := req.Validate(); err == nil {
		t.Fatal("claude: empty model accepted")
	}
}

func TestBuildDispatchEnvDshPermissionBypass(t *testing.T) {
	t.Setenv("DSH_PERMISSION_MODE", "read-only")
	env := buildDispatchEnv(DispatchRequest{Provider: "dsh", WorktreePath: "/tmp/wt"})
	found := ""
	for _, entry := range env {
		if strings.HasPrefix(entry, "DSH_PERMISSION_MODE=") {
			found = entry
		}
	}
	if found != "DSH_PERMISSION_MODE=danger-full-access" {
		t.Fatalf("dsh permission bypass not applied: %q", found)
	}

	env = buildDispatchEnv(DispatchRequest{
		Provider: "dsh", WorktreePath: "/tmp/wt",
		EnvVars: map[string]string{"DSH_PERMISSION_MODE": "workspace-write"},
	})
	found = ""
	for _, entry := range env {
		if strings.HasPrefix(entry, "DSH_PERMISSION_MODE=") {
			found = entry
		}
	}
	if found != "DSH_PERMISSION_MODE=workspace-write" {
		t.Fatalf("explicit env override not honored: %q", found)
	}

	env = buildDispatchEnv(DispatchRequest{Provider: "claude", WorktreePath: "/tmp/wt"})
	for _, entry := range env {
		if strings.HasPrefix(entry, "DSH_PERMISSION_MODE=danger-full-access") {
			t.Fatal("dsh bypass leaked into claude dispatch")
		}
	}
}

func TestResolveOutcomeCleanExitCompletesOpencode(t *testing.T) {
	base := newSessionBase(sessionBaseConfig{id: "s", completeOnCleanExit: true})
	if outcome := base.resolveOutcome(0, false); outcome.Status != StatusCompleted {
		t.Fatalf("clean exit not completed: %+v", outcome)
	}
	if outcome := base.resolveOutcome(1, false); outcome.Status != StatusFailed {
		t.Fatalf("failed exit not failed: %+v", outcome)
	}
	if outcome := base.resolveOutcome(0, true); outcome.Status != StatusCancelled {
		t.Fatalf("cancelled clean exit not cancelled: %+v", outcome)
	}

	strict := newSessionBase(sessionBaseConfig{id: "s"})
	if outcome := strict.resolveOutcome(0, false); outcome.Status != StatusFailed {
		t.Fatalf("provider without result event should fail on bare exit 0: %+v", outcome)
	}
}
