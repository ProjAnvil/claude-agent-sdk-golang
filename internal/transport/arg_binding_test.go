package transport

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"
)

// hasStandaloneToken reports whether token appears outside the fixed
// "-p" "" prefix that the Go SDK prepends to every subprocess command.
func hasStandaloneToken(args []string, token string) bool {
	if len(args) < 2 {
		return false
	}
	for _, arg := range args[2:] {
		if arg == token {
			return true
		}
	}
	return false
}

// flagValues returns the values passed as "--flag=value" arguments. It fails
// when flag appears on its own, which would mean its value was a separate
// argument (Python SDK test_transport.py helper).
func flagValues(t *testing.T, args []string, flag string) []string {
	t.Helper()
	if containsToken(args, flag) {
		t.Fatalf("%s was passed without its value attached: %v", flag, args)
	}
	prefix := flag + "="
	values := []string{}
	for _, arg := range args {
		if strings.HasPrefix(arg, prefix) {
			values = append(values, strings.TrimPrefix(arg, prefix))
		}
	}
	return values
}

// flagValue returns the single "--flag=value" value for flag.
func flagValue(t *testing.T, args []string, flag string) string {
	t.Helper()
	values := flagValues(t, args, flag)
	if len(values) != 1 {
		t.Fatalf("expected one %s=..., got %v in %v", flag, values, args)
	}
	return values[0]
}

// twoArgumentValue returns the value passed as "--flag" followed by the value.
func twoArgumentValue(t *testing.T, args []string, flag string) string {
	t.Helper()
	for _, arg := range args {
		if strings.HasPrefix(arg, flag+"=") {
			t.Fatalf("%s passed as %s=..., expected two arguments: %v", flag, flag, args)
		}
	}
	for i, arg := range args {
		if arg == flag {
			if i+1 >= len(args) {
				t.Fatalf("missing value after %s", flag)
			}
			return args[i+1]
		}
	}
	t.Fatalf("expected %s once, got none in %v", flag, args)
	return ""
}

type valueOptionCase struct {
	name  string
	flag  string
	apply func(*TransportOptions, string)
}

// valueOptionCases mirrors Python's _VALUE_OPTIONS: every option that carries
// a string value must bind a dash-leading value to its flag.
func valueOptionCases() []valueOptionCase {
	return []valueOptionCase{
		{"system_prompt", "--system-prompt", func(o *TransportOptions, v string) { o.SystemPrompt = v }},
		{"system_prompt_custom", "--system-prompt", func(o *TransportOptions, v string) { o.SystemPromptCustom = &SystemPromptCustom{Prompt: v} }},
		{"append_system_prompt", "--append-system-prompt", func(o *TransportOptions, v string) { o.SystemPromptPreset = &SystemPromptPreset{Append: v} }},
		{"system_prompt_file", "--system-prompt-file", func(o *TransportOptions, v string) { o.SystemPromptFile = &SystemPromptFile{Path: v} }},
		{"tools", "--tools", func(o *TransportOptions, v string) { o.Tools = []string{v} }},
		{"allowed_tools", "--allowedTools", func(o *TransportOptions, v string) { o.AllowedTools = []string{v} }},
		{"disallowed_tools", "--disallowedTools", func(o *TransportOptions, v string) { o.DisallowedTools = []string{v} }},
		{"model", "--model", func(o *TransportOptions, v string) { o.Model = v }},
		{"fallback_model", "--fallback-model", func(o *TransportOptions, v string) { o.FallbackModel = v }},
		{"betas", "--betas", func(o *TransportOptions, v string) { o.Betas = []string{v} }},
		{"permission_prompt_tool", "--permission-prompt-tool", func(o *TransportOptions, v string) { o.PermissionPromptToolName = v }},
		{"permission_mode", "--permission-mode", func(o *TransportOptions, v string) { o.PermissionMode = v }},
		{"add_dirs", "--add-dir", func(o *TransportOptions, v string) { o.AddDirs = []string{v} }},
		{"plugins", "--plugin-dir", func(o *TransportOptions, v string) { o.Plugins = []PluginConfig{{Type: "local", Path: v}} }},
		{"thinking_display", "--thinking-display", func(o *TransportOptions, v string) {
			o.Thinking = &ThinkingConfig{Type: "adaptive", Display: v}
		}},
		{"effort", "--effort", func(o *TransportOptions, v string) { o.Effort = v }},
		{"resume", "--resume", func(o *TransportOptions, v string) { o.Resume = v }},
		{"session_id", "--session-id", func(o *TransportOptions, v string) { o.SessionID = v }},
		{"resume_session_at", "--resume-session-at", func(o *TransportOptions, v string) { o.ResumeSessionAt = v }},
		{"resume_drops_turn", "--resume-drops-turn", func(o *TransportOptions, v string) {
			o.Resume = "abc"
			drops := v
			o.ResumeDropsTurn = &drops
		}},
		{"setting_sources", "--setting-sources", func(o *TransportOptions, v string) { o.SettingSources = []string{v} }},
		{"extra_args", "--future-flag", func(o *TransportOptions, v string) { o.ExtraArgs = map[string]string{"future-flag": v} }},
	}
}

// TestBuildCommand_DashLeadingOptionValues is the #1501 regression test. A
// value that starts with "-" must reach the CLI attached to its flag, never
// as a standalone argument that could be read as another option.
func TestBuildCommand_DashLeadingOptionValues(t *testing.T) {
	values := []string{"--help", "-p", "--version", "--model=other-model"}
	for _, tc := range valueOptionCases() {
		for _, value := range values {
			t.Run(tc.name+"/"+value, func(t *testing.T) {
				opts := &TransportOptions{}
				tc.apply(opts, value)
				args := newTestTransport(t, opts).buildCommand(context.Background()).Args[1:]
				if got := flagValue(t, args, tc.flag); got != value {
					t.Errorf("flag %s = %q, want %q", tc.flag, got, value)
				}
				if hasStandaloneToken(args, value) {
					t.Errorf("value %q passed as a standalone argument: %v", value, args)
				}
			})
		}
	}
}

// TestBuildCommand_AllValuesAttached sets every string-valued option to a
// dash-leading value and checks the whole argv shape, as Python's
// test_every_value_is_attached_when_all_options_are_set does.
func TestBuildCommand_AllValuesAttached(t *testing.T) {
	const value = "--help"
	budget := 1000
	drops := value
	opts := &TransportOptions{
		SystemPrompt:             value,
		Tools:                    []string{value},
		AllowedTools:             []string{value},
		DisallowedTools:          []string{value},
		MaxTurns:                 3,
		MaxBudgetUSD:             1.5,
		TaskBudget:               &budget,
		Model:                    value,
		FallbackModel:            value,
		Betas:                    []string{value},
		PermissionPromptToolName: value,
		PermissionMode:           value,
		Resume:                   value,
		SessionID:                value,
		Settings:                 value,
		AddDirs:                  []string{value, value},
		MCPServers: map[string]interface{}{
			"server": map[string]interface{}{"type": "stdio", "command": "/bin/server"},
		},
		ResumeSessionAt: value,
		ResumeDropsTurn: &drops,
		Agents:          map[string]interface{}{"agent": map[string]interface{}{"description": value}},
		SettingSources:  []string{value},
		Plugins:         []PluginConfig{{Type: "local", Path: value}},
		ExtraArgs:       map[string]string{"future-flag": value, "bool-flag": ""},
		Thinking:        &ThinkingConfig{Type: "enabled", BudgetTokens: 2000, Display: value},
		Effort:          value,
		OutputFormat: map[string]interface{}{
			"type": "json_schema", "schema": map[string]interface{}{"type": "object"},
		},
	}
	args := newTestTransport(t, opts).buildCommand(context.Background()).Args[1:]

	if containsToken(args, value) {
		t.Errorf("value %q passed as a standalone argument: %v", value, args)
	}
	mcpConfig := twoArgumentValue(t, args, "--mcp-config")
	if twoArgumentValue(t, args, "--settings") != "./"+value {
		t.Errorf("dash-leading --settings path lost its ./ prefix: %v", args)
	}
	standalone := []string{}
	for _, arg := range args[2:] {
		if !strings.HasPrefix(arg, "--") {
			standalone = append(standalone, arg)
		}
	}
	wantStandalone := []string{"stream-json", "./" + value, mcpConfig, "stream-json"}
	if strings.Join(standalone, "|") != strings.Join(wantStandalone, "|") {
		t.Errorf("standalone arguments = %q, want %q", standalone, wantStandalone)
	}

	wantFlags := []string{
		"--system-prompt", "--tools", "--allowedTools", "--disallowedTools",
		"--max-turns", "--max-budget-usd", "--task-budget", "--model",
		"--fallback-model", "--betas", "--permission-prompt-tool",
		"--permission-mode", "--resume", "--session-id", "--add-dir",
		"--add-dir", "--resume-session-at", "--resume-drops-turn",
		"--setting-sources", "--plugin-dir", "--future-flag",
		"--max-thinking-tokens", "--thinking-display", "--effort",
		"--json-schema", "--agents",
	}
	gotFlags := []string{}
	for _, arg := range args {
		if i := strings.Index(arg, "="); i > 0 && strings.HasPrefix(arg, "--") {
			gotFlags = append(gotFlags, arg[:i])
		}
	}
	sort.Strings(wantFlags)
	sort.Strings(gotFlags)
	if strings.Join(gotFlags, "|") != strings.Join(wantFlags, "|") {
		t.Errorf("attached flags = %q, want %q", gotFlags, wantFlags)
	}
}

// TestBuildCommand_SettingsArgumentForm keeps --settings as two arguments:
// Claude Code 2.0.69 and earlier ignore "--settings=<value>".
func TestBuildCommand_SettingsArgumentForm(t *testing.T) {
	for _, settings := range []string{
		`{"permissions":{"deny":["Bash"]}}`,
		"/path/to/settings.json",
		"relative/settings.json",
	} {
		t.Run(settings, func(t *testing.T) {
			args := newTestTransport(t, &TransportOptions{Settings: settings}).
				buildCommand(context.Background()).Args[1:]
			if got := twoArgumentValue(t, args, "--settings"); got != settings {
				t.Errorf("--settings value = %q, want %q", got, settings)
			}
		})
	}

	for _, path := range []string{"-settings.json", "--help", "-p", "--version"} {
		t.Run("dash/"+path, func(t *testing.T) {
			args := newTestTransport(t, &TransportOptions{Settings: path}).
				buildCommand(context.Background()).Args[1:]
			if got := twoArgumentValue(t, args, "--settings"); got != "./"+path {
				t.Errorf("--settings value = %q, want %q", got, "./"+path)
			}
			if hasStandaloneToken(args, path) {
				t.Errorf("dash-leading path passed as its own argument: %v", args)
			}
		})
	}

	t.Run("merged sandbox", func(t *testing.T) {
		args := newTestTransport(t, &TransportOptions{Sandbox: &SandboxSettings{Enabled: true}}).
			buildCommand(context.Background()).Args[1:]
		var settings map[string]json.RawMessage
		if err := json.Unmarshal([]byte(twoArgumentValue(t, args, "--settings")), &settings); err != nil {
			t.Fatalf("parse merged settings: %v", err)
		}
		if _, ok := settings["sandbox"]; !ok {
			t.Errorf("no sandbox in merged settings: %v", settings)
		}
	})
}

// TestBuildCommand_RawMCPConfig covers Python's mcp_servers: str | Path form.
// A raw config goes to the CLI as given; a dash-leading path is attached.
func TestBuildCommand_RawMCPConfig(t *testing.T) {
	rawJSON := `{"mcpServers":{"server":{"type":"stdio","command":"/bin/server"}}}`
	t.Run("inline JSON", func(t *testing.T) {
		args := newTestTransport(t, &TransportOptions{MCPConfig: rawJSON}).
			buildCommand(context.Background()).Args[1:]
		if got := twoArgumentValue(t, args, "--mcp-config"); got != rawJSON {
			t.Errorf("--mcp-config = %q, want raw JSON", got)
		}
	})

	t.Run("file path", func(t *testing.T) {
		args := newTestTransport(t, &TransportOptions{MCPConfig: "/path/to/mcp.json"}).
			buildCommand(context.Background()).Args[1:]
		if got := twoArgumentValue(t, args, "--mcp-config"); got != "/path/to/mcp.json" {
			t.Errorf("--mcp-config = %q, want file path", got)
		}
	})

	t.Run("dash-leading path", func(t *testing.T) {
		args := newTestTransport(t, &TransportOptions{MCPConfig: "-mcp.json"}).
			buildCommand(context.Background()).Args[1:]
		if got := flagValue(t, args, "--mcp-config"); got != "-mcp.json" {
			t.Errorf("--mcp-config = %q, want -mcp.json", got)
		}
		if hasStandaloneToken(args, "-mcp.json") {
			t.Errorf("dash-leading path passed as a standalone argument: %v", args)
		}
	})

	t.Run("raw config wins over map", func(t *testing.T) {
		args := newTestTransport(t, &TransportOptions{
			MCPConfig: rawJSON,
			MCPServers: map[string]interface{}{
				"other": map[string]interface{}{"type": "stdio", "command": "/bin/other"},
			},
		}).buildCommand(context.Background()).Args[1:]
		if got := twoArgumentValue(t, args, "--mcp-config"); got != rawJSON {
			t.Errorf("--mcp-config = %q, want raw config", got)
		}
		for _, arg := range args {
			if strings.Contains(arg, `"other"`) {
				t.Errorf("structured map leaked into argv: %v", args)
				break
			}
		}
	})
}

// TestBuildCommand_MCPConfigValuesStayInJSON mirrors Python's
// test_build_command_mcp_servers_dict_with_env_and_headers. Dash-leading
// env and header values stay inside the JSON argument.
func TestBuildCommand_MCPConfigValuesStayInJSON(t *testing.T) {
	servers := map[string]interface{}{
		"stdio-server": map[string]interface{}{
			"type":    "stdio",
			"command": "/path/to/server",
			"env":     map[string]string{"SERVER_MODE": "--verbose"},
		},
		"http-server": map[string]interface{}{
			"type":    "http",
			"url":     "https://example.com/mcp",
			"headers": map[string]string{"X-Server-Mode": "--verbose"},
		},
	}
	args := newTestTransport(t, &TransportOptions{MCPServers: servers}).
		buildCommand(context.Background()).Args[1:]

	value := twoArgumentValue(t, args, "--mcp-config")
	if !strings.HasPrefix(value, "{") {
		t.Errorf("--mcp-config = %q, want JSON", value)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		t.Fatalf("parse --mcp-config: %v", err)
	}
	want, _ := json.Marshal(map[string]interface{}{"mcpServers": servers})
	got, _ := json.Marshal(parsed)
	if string(got) != string(want) {
		t.Errorf("--mcp-config JSON = %s, want %s", got, want)
	}
	for _, arg := range args {
		if arg == value {
			continue
		}
		if strings.Contains(arg, "SERVER_MODE") || strings.Contains(arg, "X-Server-Mode") {
			t.Errorf("MCP env or header leaked into a standalone argument: %v", args)
			break
		}
	}
}

// TestBuildCommand_ContinueWithSessionStore is the #1388 regression test. A
// store with no session to continue must start fresh, not continue a local
// transcript the store never saw.
func TestBuildCommand_ContinueWithSessionStore(t *testing.T) {
	t.Run("with store", func(t *testing.T) {
		args := newTestTransport(t, &TransportOptions{
			ContinueConversation: true,
			SessionStore:         struct{}{},
		}).buildCommand(context.Background()).Args[1:]
		if containsToken(args, "--continue") {
			t.Errorf("--continue passed with a session store: %v", args)
		}
		if !containsToken(args, "--session-mirror") {
			t.Errorf("no --session-mirror with a session store: %v", args)
		}
	})

	t.Run("without store", func(t *testing.T) {
		args := newTestTransport(t, &TransportOptions{ContinueConversation: true}).
			buildCommand(context.Background()).Args[1:]
		if !containsToken(args, "--continue") {
			t.Errorf("no --continue without a session store: %v", args)
		}
	})
}

// TestBuildCommand_ExtraArgsValueBinding keeps extra_args behavior: attach a
// dash-leading value, pass an ordinary value as a second token, and emit an
// empty value as a boolean flag.
func TestBuildCommand_ExtraArgsValueBindingParity(t *testing.T) {
	args := newTestTransport(t, &TransportOptions{ExtraArgs: map[string]string{
		"future-flag": "--evil",
		"plain-flag":  "plain",
		"bool-flag":   "",
	}}).buildCommand(context.Background()).Args[1:]

	if got := flagValue(t, args, "--future-flag"); got != "--evil" {
		t.Errorf("--future-flag = %q, want --evil", got)
	}
	if containsToken(args, "--evil") {
		t.Errorf("dash-leading value passed as a standalone argument: %v", args)
	}
	if got := twoArgumentValue(t, args, "--plain-flag"); got != "plain" {
		t.Errorf("--plain-flag value = %q, want plain", got)
	}
	if !containsToken(args, "--bool-flag") {
		t.Errorf("no boolean flag --bool-flag: %v", args)
	}
}

// TestBuildCommand_OrdinaryValuesAttached checks that with ordinary values
// the only standalone arguments are the two fixed stream-json values, the
// --settings and --mcp-config values, and ordinary extra_args values.
func TestBuildCommand_OrdinaryValuesAttached(t *testing.T) {
	settings := `{"permissions":{"deny":["Bash"]}}`
	args := newTestTransport(t, &TransportOptions{
		SystemPrompt:    "You are helpful.",
		Tools:           []string{"Read", "Bash"},
		AllowedTools:    []string{"Read"},
		DisallowedTools: []string{"Bash"},
		MaxTurns:        3,
		Model:           "claude-sonnet-4-5",
		FallbackModel:   "claude-haiku-4-5",
		PermissionMode:  "default",
		Settings:        settings,
		AddDirs:         []string{"/tmp/a", "/tmp/b"},
		MCPServers: map[string]interface{}{
			"server": map[string]interface{}{"type": "stdio", "command": "/bin/server"},
		},
		SettingSources: []string{"user", "project"},
		ExtraArgs:      map[string]string{"future-flag": "plain", "bool-flag": ""},
		Effort:         "high",
	}).buildCommand(context.Background()).Args[1:]

	mcpConfig := twoArgumentValue(t, args, "--mcp-config")
	standalone := []string{}
	for _, arg := range args[2:] {
		if !strings.HasPrefix(arg, "--") {
			standalone = append(standalone, arg)
		}
	}
	want := []string{"stream-json", settings, mcpConfig, "plain", "stream-json"}
	if strings.Join(standalone, "|") != strings.Join(want, "|") {
		t.Errorf("standalone arguments = %q, want %q", standalone, want)
	}
	if got := flagValue(t, args, "--model"); got != "claude-sonnet-4-5" {
		t.Errorf("--model = %q, want claude-sonnet-4-5", got)
	}
	dirs := flagValues(t, args, "--add-dir")
	if strings.Join(dirs, "|") != "/tmp/a|/tmp/b" {
		t.Errorf("--add-dir values = %q, want [/tmp/a /tmp/b]", dirs)
	}
	if got := flagValue(t, args, "--setting-sources"); got != "user,project" {
		t.Errorf("--setting-sources = %q, want user,project", got)
	}
}
