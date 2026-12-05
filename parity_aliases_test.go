package claude

import "testing"

func TestParityThinkingConfigConstructors(t *testing.T) {
	adaptive := NewThinkingConfigAdaptive("summarized")
	if adaptive.Type != "adaptive" || adaptive.Display != "summarized" {
		t.Errorf("adaptive = %+v", adaptive)
	}
	enabled := NewThinkingConfigEnabled(2000, "omitted")
	if enabled.Type != "enabled" || enabled.BudgetTokens != 2000 || enabled.Display != "omitted" {
		t.Errorf("enabled = %+v", enabled)
	}
	disabled := NewThinkingConfigDisabled()
	if disabled.Type != "disabled" || disabled.Display != "" {
		t.Errorf("disabled = %+v", disabled)
	}

	var _ ThinkingConfigAdaptive = *adaptive
	var _ ThinkingConfigEnabled = *enabled
	var _ ThinkingConfigDisabled = *disabled
}

func TestParityTerminalTaskStatusesAlias(t *testing.T) {
	if !TERMINAL_TASK_STATUSES["completed"] || !TERMINAL_TASK_STATUSES["killed"] {
		t.Errorf("TERMINAL_TASK_STATUSES = %v", TERMINAL_TASK_STATUSES)
	}
}

func TestParityNamedAliases(t *testing.T) {
	var canUse CanUseTool
	var hookOutput HookJSONOutput
	var plugin SdkPluginConfig
	if canUse != nil {
		t.Error("zero CanUseTool must be nil")
	}
	if hookOutput.Continue != nil {
		t.Errorf("zero HookJSONOutput = %+v", hookOutput)
	}
	if plugin.Type != "" {
		t.Errorf("zero SdkPluginConfig = %+v", plugin)
	}
}
