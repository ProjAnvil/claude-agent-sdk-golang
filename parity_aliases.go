package claude

// This file exposes public names used by the Python SDK. Each alias names
// an existing Go type. No behavior changes.

// CanUseTool is the Python SDK name for CanUseToolFunc.
type CanUseTool = CanUseToolFunc

// HookJSONOutput is the Python SDK name for HookOutput.
type HookJSONOutput = HookOutput

// SdkPluginConfig is the Python SDK name for PluginConfig.
type SdkPluginConfig = PluginConfig

// ThinkingConfigAdaptive names the adaptive ThinkingConfig variant.
type ThinkingConfigAdaptive = ThinkingConfig

// ThinkingConfigEnabled names the enabled ThinkingConfig variant.
type ThinkingConfigEnabled = ThinkingConfig

// ThinkingConfigDisabled names the disabled ThinkingConfig variant.
type ThinkingConfigDisabled = ThinkingConfig

// TERMINAL_TASK_STATUSES is the Python SDK name for TerminalTaskStatuses.
var TERMINAL_TASK_STATUSES = TerminalTaskStatuses

// NewThinkingConfigAdaptive builds an adaptive ThinkingConfig.
func NewThinkingConfigAdaptive(display string) *ThinkingConfig {
	return &ThinkingConfig{Type: "adaptive", Display: display}
}

// NewThinkingConfigEnabled builds an enabled ThinkingConfig with a token budget.
func NewThinkingConfigEnabled(budgetTokens int, display string) *ThinkingConfig {
	return &ThinkingConfig{Type: "enabled", BudgetTokens: budgetTokens, Display: display}
}

// NewThinkingConfigDisabled builds a disabled ThinkingConfig.
func NewThinkingConfigDisabled() *ThinkingConfig {
	return &ThinkingConfig{Type: "disabled"}
}
