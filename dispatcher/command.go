package dispatcher

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/poteto/noodle/internal/shellx"
	"github.com/poteto/noodle/internal/stringx"
)

const codexSkillRefsLimitBytes = 50 * 1024

// claudeBaseArgs returns the canonical Claude CLI flags for a dispatch request.
// Callers prepend the binary path and append site-specific extras.
func claudeBaseArgs(req DispatchRequest, systemPrompt string) []string {
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
		"--permission-mode", "bypassPermissions",
	}
	if req.MaxTurns > 0 {
		args = append(args, "--max-turns", strconv.Itoa(req.MaxTurns))
	}
	if req.BudgetCap > 0 {
		args = append(args, "--max-budget-usd", fmt.Sprintf("%.2f", req.BudgetCap))
	}
	if strings.TrimSpace(req.Model) != "" {
		args = append(args, "--model", req.Model)
	}
	if strings.TrimSpace(req.ReasoningLevel) != "" {
		args = append(args, "--effort", req.ReasoningLevel)
	}
	if strings.TrimSpace(systemPrompt) != "" {
		args = append(args, "--append-system-prompt", systemPrompt)
	}
	return args
}

// codexBaseArgs returns the canonical Codex CLI flags for a dispatch request.
// Callers prepend the binary path and append site-specific extras.
func codexBaseArgs(req DispatchRequest) []string {
	args := []string{
		"exec",
		"--dangerously-bypass-approvals-and-sandbox",
		"--skip-git-repo-check",
		"--json",
	}
	if strings.TrimSpace(req.Model) != "" {
		args = append(args, "--model", req.Model)
	}
	return args
}

// opencodeBaseArgs returns the canonical OpenCode CLI flags for a dispatch
// request. The prompt travels over stdin (message argument omitted) and the
// run streams NDJSON part events via --format json. --auto approves
// permissions that are not explicitly denied, matching the autonomous cook
// contract. Callers prepend the binary path and append site-specific extras.
func opencodeBaseArgs(req DispatchRequest) []string {
	args := []string{
		"run",
		"--format", "json",
		"--auto",
	}
	if strings.TrimSpace(req.Model) != "" {
		args = append(args, "--model", req.Model)
	}
	return args
}

// dshBaseArgs returns the canonical DeepSeek Harness (dsh) headless flags for
// a dispatch request. The task travels over stdin via the "-" positional and
// --json projects the run as newline-delimited events. dsh resolves its model
// from the booted profile, so req.Model is not passed through. Callers prepend
// the binary path and append site-specific extras.
func dshBaseArgs(req DispatchRequest) []string {
	return []string{
		"headless",
		"--json",
		"-",
	}
}

// hermesBaseArgs returns the canonical Hermes Agent flags for a dispatch
// request. The query travels over stdin via --query-file -, --oneshot answers
// and exits, and --format stream-json emits the orchestrator event protocol.
// --yolo and --accept-hooks bypass approval prompts that a headless cook
// cannot answer. Callers prepend the binary path and append site-specific extras.
func hermesBaseArgs(req DispatchRequest) []string {
	args := []string{
		"chat",
		"--format", "stream-json",
		"--query-file", "-",
		"--oneshot",
		"--yolo",
		"--accept-hooks",
	}
	if strings.TrimSpace(req.Model) != "" {
		args = append(args, "-m", req.Model)
	}
	if strings.TrimSpace(req.ReasoningLevel) != "" {
		args = append(args, "--reasoning", req.ReasoningLevel)
	}
	if req.MaxTurns > 0 {
		args = append(args, "--max-turns", strconv.Itoa(req.MaxTurns))
	}
	return args
}

// isOneShotStdinProvider reports whether the provider consumes its prompt
// from stdin and streams NDJSON events until exit, with no interactive
// steering channel (unlike claude's bidirectional stream-json controller).
func isOneShotStdinProvider(provider string) bool {
	switch provider {
	case "codex", "opencode", "dsh", "hermes":
		return true
	}
	return false
}

func generateSessionID(name string) (string, error) {
	randBytes := make([]byte, 3)
	if _, err := rand.Read(randBytes); err != nil {
		return "", err
	}
	base := shellx.SanitizeToken(name, "cook")
	timestamp := time.Now().UTC().Format("20060102-150405")
	return fmt.Sprintf("%s-%s-%x", base, timestamp, randBytes), nil
}

func sessionPaths(runtimeDir, sessionID string) (sessionDir, promptPath, stampedPath, canonicalPath, stderrPath string) {
	sessionDir = filepath.Join(runtimeDir, "sessions", sessionID)
	promptPath = filepath.Join(sessionDir, "prompt.txt")
	stampedPath = filepath.Join(sessionDir, "raw.ndjson")
	canonicalPath = filepath.Join(sessionDir, "canonical.ndjson")
	stderrPath = filepath.Join(sessionDir, "stderr.log")
	return
}

func inputPath(sessionDir string) string {
	return filepath.Join(sessionDir, "input.txt")
}

// resolveTemplateVars replaces {{key}} placeholders with verbatim values.
// No shell quoting — the template author controls quoting in their template.
func resolveTemplateVars(tmpl string, vars map[string]string) string {
	result := tmpl
	for key, value := range vars {
		result = strings.ReplaceAll(result, "{{"+key+"}}", value)
	}
	return result
}

func buildDispatchEnv(req DispatchRequest) []string {
	env := make([]string, 0, len(os.Environ())+len(req.EnvVars)+4)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(key, "CLAUDECODE") {
			continue
		}
		env = append(env, entry)
	}

	env = append(env, "NOODLE_WORKTREE="+req.WorktreePath)
	env = append(env, "NOODLE_PROVIDER="+req.Provider)
	env = append(env, "NOODLE_MODEL="+req.Model)
	if req.ReasoningLevel != "" {
		env = append(env, "NOODLE_REASONING_LEVEL="+req.ReasoningLevel)
	}
	if stringx.Normalize(req.Provider) == "dsh" {
		// dsh confines its tools to a workspace-write sandbox rooted at the
		// session cwd by default. Noodle worktrees keep their git admin dir
		// in the parent checkout, so commits inside a worktree need the full
		// bypass — the dsh parity of claude/codex danger flags. An explicit
		// DSH_PERMISSION_MODE in the environment or request wins.
		if _, requested := req.EnvVars["DSH_PERMISSION_MODE"]; !requested && os.Getenv("DSH_PERMISSION_MODE") == "" {
			env = append(env, "DSH_PERMISSION_MODE=danger-full-access")
		}
	}
	for key, value := range req.EnvVars {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		env = append(env, key+"="+value)
	}
	return env
}

func composePrompts(provider, requestPrompt, preamble, skillSystemPrompt string) (systemPrompt, finalPrompt string) {
	finalPrompt = requestPrompt
	fullSystemPrompt := stringx.JoinNonEmpty("\n\n", preamble, skillSystemPrompt)
	switch stringx.Normalize(provider) {
	case "claude":
		systemPrompt = fullSystemPrompt
		return systemPrompt, finalPrompt
	case "codex":
		// Codex loads skills natively via Skill(name) — only inline the preamble.
		if strings.TrimSpace(preamble) != "" {
			finalPrompt = requestPrompt + "\n\n---\n\n" + preamble
		}
		return systemPrompt, finalPrompt
	case "opencode", "dsh", "hermes":
		// No system-prompt channel on these CLIs — inline the preamble and
		// the resolved skill bundle so the cook sees its full contract.
		if strings.TrimSpace(fullSystemPrompt) != "" {
			finalPrompt = requestPrompt + "\n\n---\n\n" + fullSystemPrompt
		}
		return systemPrompt, finalPrompt
	}
	return systemPrompt, finalPrompt
}

