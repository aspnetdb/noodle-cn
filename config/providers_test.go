package config

import "testing"

func TestParseAcceptsDshAndOpencodeProviders(t *testing.T) {
	for _, provider := range []string{"dsh", "opencode"} {
		config, err := Parse([]byte("[routing.defaults]\nprovider = \"" + provider + "\"\n"))
		if err != nil {
			t.Fatalf("parse %s: %v", provider, err)
		}
		if config.Routing.Defaults.Provider != provider {
			t.Fatalf("%s provider not kept: %q", provider, config.Routing.Defaults.Provider)
		}
		if config.Routing.Defaults.Model != "" {
			t.Fatalf("%s: model should stay empty (self-selected), got %q", provider, config.Routing.Defaults.Model)
		}
		result := Validate(config)
		for _, diagnostic := range result.Diagnostics {
			if diagnostic.Severity == DiagnosticSeverityFatal {
				t.Fatalf("%s: unexpected fatal diagnostic: %+v", provider, diagnostic)
			}
		}
	}
}

func TestParseClaudeStillDefaultsModel(t *testing.T) {
	config, err := Parse([]byte("[routing.defaults]\nprovider = \"claude\"\n"))
	if err != nil {
		t.Fatalf("parse claude: %v", err)
	}
	if config.Routing.Defaults.Model == "" {
		t.Fatal("claude model default not applied")
	}
}

func TestAgentsConfigParsesDshAndOpencode(t *testing.T) {
	config, err := Parse([]byte(`
[agents.dsh]
path = "~/bin"
args = ["--profile", "headless"]

[agents.opencode]
args = ["--pure"]
`))
	if err != nil {
		t.Fatalf("parse agents: %v", err)
	}
	if config.Agents.Dsh.Path != "~/bin" || len(config.Agents.Dsh.Args) != 2 {
		t.Fatalf("dsh agent config not parsed: %+v", config.Agents.Dsh)
	}
	if len(config.Agents.Opencode.Args) != 1 {
		t.Fatalf("opencode agent config not parsed: %+v", config.Agents.Opencode)
	}
}
