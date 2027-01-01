package dispatcher

import (
	"reflect"
	"testing"
)

func TestOpencodeBaseArgs(t *testing.T) {
	got := opencodeBaseArgs(DispatchRequest{Provider: "opencode", Model: "anthropic/claude-sonnet-4-5"})
	want := []string{"run", "--format", "json", "--auto", "--model", "anthropic/claude-sonnet-4-5"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("opencode args mismatch:\n got %#v\nwant %#v", got, want)
	}

	got = opencodeBaseArgs(DispatchRequest{Provider: "opencode"})
	want = []string{"run", "--format", "json", "--auto"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("opencode args without model mismatch:\n got %#v\nwant %#v", got, want)
	}
}

func TestDshBaseArgs(t *testing.T) {
	got := dshBaseArgs(DispatchRequest{Provider: "dsh", Model: "deepseek-chat"})
	want := []string{"headless", "--json", "-"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("dsh args mismatch:\n got %#v\nwant %#v", got, want)
	}
}

func TestHermesBaseArgs(t *testing.T) {
	got := hermesBaseArgs(DispatchRequest{
		Provider:       "hermes",
		Model:          "hermes-model",
		ReasoningLevel: "high",
		MaxTurns:       12,
	})
	want := []string{
		"chat", "--format", "stream-json", "--query-file", "-", "--oneshot", "--yolo", "--accept-hooks",
		"-m", "hermes-model", "--reasoning", "high", "--max-turns", "12",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("hermes args mismatch:\n got %#v\nwant %#v", got, want)
	}

	got = hermesBaseArgs(DispatchRequest{Provider: "hermes"})
	want = []string{"chat", "--format", "stream-json", "--query-file", "-", "--oneshot", "--yolo", "--accept-hooks"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("hermes minimal args mismatch:\n got %#v\nwant %#v", got, want)
	}
}

func TestComposePromptsInlinesSystemContentForOneShotProviders(t *testing.T) {
	for _, provider := range []string{"opencode", "dsh", "hermes"} {
		systemPrompt, finalPrompt := composePrompts(provider, "TASK", "PREAMBLE", "SKILL")
		if systemPrompt != "" {
			t.Fatalf("%s: system prompt must stay empty, got %q", provider, systemPrompt)
		}
		want := "TASK\n\n---\n\nPREAMBLE\n\nSKILL"
		if finalPrompt != want {
			t.Fatalf("%s: prompt mismatch:\n got %q\nwant %q", provider, finalPrompt, want)
		}
	}

	// Without preamble or skill content the prompt passes through untouched.
	if _, finalPrompt := composePrompts("dsh", "TASK", "", ""); finalPrompt != "TASK" {
		t.Fatalf("dsh bare prompt mismatch: got %q", finalPrompt)
	}

	// Claude keeps the dedicated system-prompt channel.
	systemPrompt, finalPrompt := composePrompts("claude", "TASK", "PREAMBLE", "SKILL")
	if systemPrompt != "PREAMBLE\n\nSKILL" || finalPrompt != "TASK" {
		t.Fatalf("claude composition mismatch: system=%q final=%q", systemPrompt, finalPrompt)
	}

	// Codex inlines only the preamble; skills load natively via Skill(name).
	systemPrompt, finalPrompt = composePrompts("codex", "TASK", "PREAMBLE", "SKILL")
	if systemPrompt != "" || finalPrompt != "TASK\n\n---\n\nPREAMBLE" {
		t.Fatalf("codex composition mismatch: system=%q final=%q", systemPrompt, finalPrompt)
	}
}

func TestIsOneShotStdinProvider(t *testing.T) {
	for _, provider := range []string{"codex", "opencode", "dsh", "hermes"} {
		if !isOneShotStdinProvider(provider) {
			t.Fatalf("expected %q to be a one-shot stdin provider", provider)
		}
	}
	for _, provider := range []string{"claude", "", "mystery"} {
		if isOneShotStdinProvider(provider) {
			t.Fatalf("expected %q not to be a one-shot stdin provider", provider)
		}
	}
}

func TestProviderConfigForMapsExtendedProviders(t *testing.T) {
	dispatcher := &ProcessDispatcher{
		providerConfigs: ProviderConfigs{
			Claude:   ProviderConfig{Path: "/claude-dir"},
			Codex:    ProviderConfig{Path: "/codex-dir"},
			Opencode: ProviderConfig{Path: "/opencode-dir", Args: []string{"--archived"}},
			Dsh:      ProviderConfig{Path: "/dsh-dir"},
			Hermes:   ProviderConfig{Path: "/hermes-dir"},
		},
	}

	cases := []struct {
		provider string
		wantPath string
		wantArgs []string
	}{
		{"opencode", "/opencode-dir", []string{"--archived"}},
		{"DSH", "/dsh-dir", nil},
		{"hermes", "/hermes-dir", nil},
		{"codex", "/codex-dir", nil},
		{"claude", "/claude-dir", nil},
		{"mystery", "/claude-dir", nil},
	}
	for _, testCase := range cases {
		config, binary := dispatcher.providerConfigFor(testCase.provider)
		if config.Path != testCase.wantPath {
			t.Fatalf("%s: path mismatch: got %q want %q", testCase.provider, config.Path, testCase.wantPath)
		}
		if !reflect.DeepEqual(config.Args, testCase.wantArgs) {
			t.Fatalf("%s: args mismatch: got %#v want %#v", testCase.provider, config.Args, testCase.wantArgs)
		}
		if binary == "" {
			t.Fatalf("%s: binary name must not be empty", testCase.provider)
		}
	}
}

func TestBuildDispatchEnvDshSandboxBypass(t *testing.T) {
	t.Setenv("DSH_PERMISSION_MODE", "")

	env := buildDispatchEnv(DispatchRequest{Provider: "dsh", Model: "deepseek-chat"})
	if !containsEnv(env, "DSH_PERMISSION_MODE=danger-full-access") {
		t.Fatalf("dsh dispatch should default to danger-full-access, got %v", filterEnv(env, "DSH_PERMISSION_MODE"))
	}

	env = buildDispatchEnv(DispatchRequest{Provider: "claude"})
	for _, entry := range filterEnv(env, "DSH_PERMISSION_MODE") {
		if entry != "DSH_PERMISSION_MODE=" {
			t.Fatalf("claude dispatch should not set DSH_PERMISSION_MODE, got %v", filterEnv(env, "DSH_PERMISSION_MODE"))
		}
	}

	env = buildDispatchEnv(DispatchRequest{
		Provider: "dsh",
		EnvVars:  map[string]string{"DSH_PERMISSION_MODE": "workspace-write"},
	})
	if !containsEnv(env, "DSH_PERMISSION_MODE=workspace-write") || containsEnv(env, "DSH_PERMISSION_MODE=danger-full-access") {
		t.Fatalf("explicit request env should win, got %v", filterEnv(env, "DSH_PERMISSION_MODE"))
	}

	t.Setenv("DSH_PERMISSION_MODE", "workspace-write")
	env = buildDispatchEnv(DispatchRequest{Provider: "dsh"})
	if containsEnv(env, "DSH_PERMISSION_MODE=danger-full-access") {
		t.Fatalf("ambient env should suppress injection, got %v", filterEnv(env, "DSH_PERMISSION_MODE"))
	}
}

func containsEnv(env []string, entry string) bool {
	for _, e := range env {
		if e == entry {
			return true
		}
	}
	return false
}

func filterEnv(env []string, key string) []string {
	var out []string
	for _, e := range env {
		if len(e) >= len(key)+1 && e[:len(key)+1] == key+"=" {
			out = append(out, e)
		}
	}
	return out
}
