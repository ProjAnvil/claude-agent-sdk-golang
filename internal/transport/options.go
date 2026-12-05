package transport

// TransportOptions contains options needed by the transport layer.
// This is a subset of ClaudeAgentOptions to avoid circular imports.
type TransportOptions struct {
	Tools              []string
	ToolsPreset        *ToolsPreset
	AllowedTools       []string
	SystemPrompt       string
	SystemPromptPreset *SystemPromptPreset
	MCPServers         map[string]interface{}
	// MCPConfig is a raw MCP config JSON string or config file path.
	// It wins over MCPServers when set.
	MCPConfig                string
	PermissionMode           string
	ContinueConversation     bool
	Resume                   string
	MaxTurns                 int
	MaxBudgetUSD             float64
	DisallowedTools          []string
	Model                    string
	FallbackModel            string
	Betas                    []string
	PermissionPromptToolName string
	CWD                      string
	CLIPath                  string
	Settings                 string
	AddDirs                  []string
	Env                      map[string]string
	ExtraArgs                map[string]string
	MaxBufferSize            int
	StderrCallback           func(string)
	IncludePartialMessages   bool
	ForkSession              bool
	Agents                   map[string]interface{}
	SettingSources           []string
	Plugins                  []PluginConfig
	MaxThinkingTokens        int
	Thinking                 *ThinkingConfig
	OutputFormat             map[string]interface{}
	EnableFileCheckpointing  bool
	Sandbox                  *SandboxSettings
	// Effort controls thinking depth ("low", "medium", "high", "max").
	Effort string
	// SessionID is the session ID for resuming a session.
	SessionID string
	// TaskBudget is the total task budget in tokens.
	TaskBudget *int
	// SystemPromptFile is the path to a file containing the system prompt.
	SystemPromptFile *SystemPromptFile
	// SystemPromptCustom is a custom system prompt (sent as
	// --system-prompt=<prompt>). Snapshot is not a CLI flag — it travels in
	// the initialize request — so buildCommand ignores it.
	SystemPromptCustom *SystemPromptCustom
	// Skills is an optional skill allowlist. Accepted values:
	//   nil  → no SDK auto-configuration (CLI defaults apply)
	//   "all" → enable every discovered skill (Skill tool injected)
	//   []string → enable only the named skills (Skill(name) entries injected)
	Skills interface{}
	// StrictMCPConfig when true, only use MCP servers from --mcp-config.
	StrictMCPConfig bool
	// IncludeHookEvents when true, emit hook events in the message stream.
	// SessionStart and Setup events are emitted regardless of this setting.
	IncludeHookEvents bool
	// ResumeSessionAt, when resuming, only loads the conversation up to and
	// including the message with this UUID. Use with Resume (and usually
	// ForkSession) to branch from an earlier point in the conversation.
	ResumeSessionAt string
	// ResumeDropsTurn, with ResumeSessionAt, is the UUID of the user prompt
	// whose turn this truncating resume intends to discard. A non-nil pointer
	// is always forwarded — even to an empty string — so the CLI rejects a
	// malformed declaration instead of the SDK silently disarming the guard.
	ResumeDropsTurn *string
	// SessionStore is the store adapter for mirroring session transcripts.
	// When set, --session-mirror is passed to the CLI subprocess.
	// The interface uses interface{} here to avoid circular imports with the
	// claude package; the actual value must satisfy the claude.SessionStore interface.
	SessionStore interface{}
	// VerbatimPrompts marks every user message the transport writes as
	// client_composed so the CLI delivers it as written (see
	// StampUserMessage, applied in streamInput). Requires CLI 2.1.248+;
	// older CLIs ignore the field (Connect warns about them).
	VerbatimPrompts bool
	// ClientApp sets CLAUDE_AGENT_SDK_CLIENT_APP for the CLI subprocess when
	// non-nil. It wins over a value in Env. A pointer to an empty string is
	// an explicit opt-out. The Go SDK never derives a label: Go binaries
	// have no installed-distribution metadata to read.
	ClientApp *string
}

// SystemPromptFile represents a file-based system prompt.
type SystemPromptFile struct {
	Type string
	Path string
}

// SystemPromptPreset represents a system prompt preset.
type SystemPromptPreset struct {
	Type   string
	Preset string
	Append string
}

// SystemPromptCustom represents a custom system prompt that can also carry
// snapshot semantics. Snapshot is kept for parity with the public type but
// is not a CLI flag: it only travels in the initialize request.
type SystemPromptCustom struct {
	Type     string
	Prompt   string
	Snapshot *bool
}

// ToolsPreset represents a tools preset.
type ToolsPreset struct {
	Type   string
	Preset string
}

// PluginConfig represents a plugin configuration.
type PluginConfig struct {
	Type string
	Path string
}

// ThinkingConfig represents thinking configuration.
type ThinkingConfig struct {
	Type         string `json:"type"` // "adaptive", "enabled", "disabled"
	BudgetTokens int    `json:"budget_tokens,omitempty"`
	// Display controls how thinking text is surfaced: "summarized" or "omitted".
	// Only valid for "adaptive" and "enabled" types.
	Display string `json:"display,omitempty"` // "summarized" or "omitted"
}

// SandboxSettings configures bash command sandboxing.
type SandboxSettings struct {
	Enabled                   bool                    `json:"enabled,omitempty"`
	AutoAllowBashIfSandboxed  bool                    `json:"autoAllowBashIfSandboxed,omitempty"`
	ExcludedCommands          []string                `json:"excludedCommands,omitempty"`
	AllowUnsandboxedCommands  bool                    `json:"allowUnsandboxedCommands,omitempty"`
	Network                   *SandboxNetworkConfig   `json:"network,omitempty"`
	IgnoreViolations          SandboxIgnoreViolations `json:"ignoreViolations,omitempty"`
	EnableWeakerNestedSandbox bool                    `json:"enableWeakerNestedSandbox,omitempty"`
}

// SandboxNetworkConfig configures network settings for sandbox.
type SandboxNetworkConfig struct {
	AllowedDomains          []string `json:"allowedDomains,omitempty"`
	DeniedDomains           []string `json:"deniedDomains,omitempty"`
	AllowManagedDomainsOnly bool     `json:"allowManagedDomainsOnly,omitempty"`
	AllowUnixSockets        []string `json:"allowUnixSockets,omitempty"`
	AllowAllUnixSockets     bool     `json:"allowAllUnixSockets,omitempty"`
	AllowLocalBinding       bool     `json:"allowLocalBinding,omitempty"`
	AllowMachLookup         []string `json:"allowMachLookup,omitempty"`
	HTTPProxyPort           int      `json:"httpProxyPort,omitempty"`
	SOCKSProxyPort          int      `json:"socksProxyPort,omitempty"`
}

// SandboxIgnoreViolations maps a command pattern to the violation substrings
// to leave unreported. The pattern "*" matches every command; both checks
// are plain substring matches, not globs. This only affects which violations
// are reported, not what the sandbox blocks.
type SandboxIgnoreViolations map[string][]string

// DefaultTransportOptions returns default options.
func DefaultTransportOptions() *TransportOptions {
	return &TransportOptions{
		MaxBufferSize: 1024 * 1024, // 1MB
	}
}
