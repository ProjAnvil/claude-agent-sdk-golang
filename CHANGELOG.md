# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.190] - 2026-12-05

### Highlights

- Synchronizes the Go SDK with Python SDK **v0.2.190** plus the follow-up
  transport fix on `main`. `Version` and `CLAUDE_AGENT_SDK_VERSION` are now
  `0.2.190`. Python's bundled CLI reference moves from 2.1.330 to 2.1.337;
  the Go SDK does not bundle a CLI.

### Added

- **`ClaudeAgentOptions.MCPConfig`**: passes an MCP config JSON string or a
  config file path as `--mcp-config`, matching Python's `mcp_servers:
  str | Path` form. A dash-leading path is attached with `=`. The raw
  config wins over `MCPServers` when both are set.
- **Public name parity aliases**: `CanUseTool`, `HookJSONOutput`,
  `SdkPluginConfig`, `ThinkingConfigAdaptive`, `ThinkingConfigEnabled`,
  `ThinkingConfigDisabled` and `TERMINAL_TASK_STATUSES`. Constructors
  `NewThinkingConfigAdaptive`, `NewThinkingConfigEnabled` and
  `NewThinkingConfigDisabled` set the discriminator and fields.
- **`CanUseToolShadowedWarning`**: exported advisory type. Set
  `ClaudeAgentOptions.WarningCallback` to receive or suppress advisories;
  without it advisories still go to the default slog logger.

### Changed

- **CLI argument binding (Python #1501)**: every value-carrying option now
  goes to the CLI as one `--flag=value` argument. A value that starts with
  `-` stays bound to its flag and cannot be read as a separate option.
  `--settings` and `--mcp-config` keep the two-argument form for CLI
  compatibility; a dash-leading `--settings` path gets a `./` prefix.
- **`--continue` with a `SessionStore` (Python #1388)**: when a store has no
  session to continue, the subprocess starts fresh instead of falling back
  to a local transcript the store never saw.
- **Client app derivation is intentionally not ported.** Python gates it on
  Claude Code 999.0.0, documents that no released CLI qualifies, and current
  CLIs do not read the derived variable. Set `ClientApp` explicitly instead.
  The Go SDK still strips inherited derived labels.

## [0.2.187] - 2026-11-22

### Highlights

- Synchronizes the Go SDK with Python SDK **v0.2.187** (from v0.2.176,
  spanning v0.2.177 through v0.2.187). Bundled CLI reference moves from
  2.1.316 to 2.1.330.
- `Version` and the `CLAUDE_AGENT_SDK_VERSION` value are now `0.2.187`. The
  transport copy had drifted to `0.2.166` and is corrected.
- Also closes the remaining Python SDK parity gaps: public `Transport`
  injection, `ReceiveMessages`, W3C trace context propagation,
  `DebugStderr` and typed per-event hook inputs.

### Added

- **`HookMatcher.OnFailure` (Python #1460)**: `"block"` fails closed when a
  hook callback fails; `"continue"` keeps the old behavior. `Initialize`
  sends `onFailure` to the CLI and returns `CLIConnectionError` when the
  responder does not report `hook_on_failure_supported`, or reports
  `hooks_applied: false`. Unknown values are treated as `"block"` because
  the CLI does.
- **`user_message_uuid` / `user_message_uuids` (Python #1505)**: exposed on
  `AssistantMessage`, `ResultMessage` and `StreamEvent`, and parsed from the
  corresponding CLI frames. An empty list stays distinguishable from an
  absent one.
- **`ClaudeAgentOptions.ClientApp` (Python #1432)**: sets
  `CLAUDE_AGENT_SDK_CLIENT_APP` for the CLI subprocess, wins over `Env`, and
  accepts a pointer to `""` as an explicit opt-out. The SDK strips any
  inherited `CLAUDE_AGENT_SDK_DERIVED_CLIENT_APP` value. Go does not derive
  an app label: Go binaries have no installed-distribution metadata.
- `PermissionRuleValue.RuleContentIsSet` preserves an explicit empty
  `ruleContent` when echoing a CLI permission suggestion.
- **Public `Transport` interface**: external code can now implement
  `Connect`, `Write`, `ReadMessages`, `Errors`, `EndInput`, `Close` and
  `IsReady`. Pass it via `ClaudeAgentOptions.Transport`,
  `QueryWithTransport()` or `NewClient(opts, transport)`. A custom transport
  bypasses the subprocess factory, receives no CLI flags, and skips
  store-backed session resume. Mirrors the Python SDK's `Transport` ABC and
  `query(..., transport=...)`.
- **`ClaudeSDKClient.ReceiveMessages(ctx)`**: returns every message until
  the stream ends. `ReceiveResponse()` still stops at the first
  `ResultMessage`.
- **W3C trace context propagation**: the active span's `TRACEPARENT` and
  `TRACESTATE` now reach the CLI subprocess. Stale inherited values are
  scrubbed only when a span is active, and explicit `Env` values win. Adds
  `go.opentelemetry.io/otel v1.38.0` as a direct dependency.
- **`ClaudeAgentOptions.DebugStderr`**: API-parity field. The Python SDK
  declares `debug_stderr` but never reads it, so this is a documented no-op.
  Use `StderrCallback` to receive CLI stderr.
- **Typed per-event hook inputs**: added `BaseHookInput` and ten exported
  types matching the Python SDK's `HookInput` union: `PreToolUseHookInput`,
  `PostToolUseHookInput`, `PostToolUseFailureHookInput`,
  `UserPromptSubmitHookInput`, `StopHookInput`, `SubagentStopHookInput`,
  `PreCompactHookInput`, `NotificationHookInput`, `SubagentStartHookInput`
  and `PermissionRequestHookInput`. They implement the `TypedHookInput`
  discriminated interface. `HookInput.Typed()` narrows by `hook_event_name`;
  `ParseTypedHookInput()` decodes a raw control frame directly;
  `TypedHookCallback()` adapts a typed callback to the existing
  `HookCallback` signature. The flat `HookInput` struct and `HookCallback`
  are unchanged, so existing callers are unaffected. An event with no typed
  input returns an error.

### Fixed

- **Permission updates now use the wire shape the CLI accepts (Python
  #1502)**: `destination` is always sent and defaults to `"session"`,
  `ruleContent` is omitted for whole-tool rules, and a missing required
  field or unknown update type is an error. A malformed update drops every
  update in the same allow result (all-or-nothing) but still allows the
  tool call. `PermissionResultAllow.UpdatedPermissions` and
  `ToolPermissionContext.Suggestions` are no longer dropped when converting
  public options to the internal query config.
- **Sandbox settings (Python #1426)**: sandbox is now merged into
  `--settings` as the Python SDK does, instead of being passed through a
  `--sandbox` flag the upstream SDK never uses. Settings files resolve
  against `cwd`, tolerate a UTF-8 BOM, and any load failure returns
  `CLIConnectionError` rather than silently dropping the caller's rules.
- **CLI version check from the init frame (Python #1483)**: the SDK no
  longer spawns a second `<cli_path> -v` process. It reads
  `claude_code_version` from the first `system/init` frame, warns once, and
  still honors `CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK`.
- **Windows CLI discovery (Python #1484)**: only native `claude.exe`
  binaries in absolute `PATH` entries are returned. Relative entries, the
  working directory, and shim/wrapper hits no longer shadow a native
  install.

### Tests

- Ported the Python unit tests for hook `on_failure`, permission-update
  wire shape and suggestion round trips, user message uuid parsing, client
  app env precedence, merged settings loading, init-frame version checks,
  and Windows CLI discovery. Replaced the obsolete `-v` probe tests.
- Added coverage for custom-transport routing, `ReceiveMessages` continuing
  past a `ResultMessage`, and trace-context injection precedence.
- Added `coverage_gaps_test.go` and extended `settings_merge_test.go` to
  cover the remaining branches of the new conversion helpers, typed hook
  input decoding, hook-specific output error paths and
  `ReceiveMessages` cancellation. Core packages now measure 97.5% (root),
  97.0% (`internal`) and 98.5% (`internal/transport`).

## [0.2.176] - 2026-11-02

### Highlights

- Synchronizes the Go SDK with Python SDK **v0.2.176**, including the
  session-history fix released in Python v0.2.170.
- Session readers now retain every tool call and result from parallel turns
  instead of returning only the branch continued by the next response.

### Fixed

- **Complete parallel tool history (Python #1422, `beffc50`)**:
  recover assistant entries sharing an on-chain API response ID and their
  orphaned tool results after that response's last on-chain entry. Keep
  calls before results, sort recovered entries stably by timestamp, and
  preserve file/call ordering for timestamp ties.
- Match stray results using `sourceToolAssistantUUID` or an unambiguous
  `tool_use_id`, only across entries written by the same agent. Do not
  revive abandoned responses, import another agent's stray results, or
  duplicate already-answered calls.
- Preserve optional transcript metadata needed for recovery (`agentId`,
  `timestamp`, `sourceToolAssistantUUID`) without discarding otherwise valid
  messages when that metadata is not a string.
- Apply the shared fix to filesystem and SessionStore readers, including
  subagent readers. Pagination includes recovered entries, and subagent
  parent metadata remains intact. Sequential-chain and compaction behavior
  are unchanged.

### Documentation

- Clarify that `IncludeHookEvents` does not suppress `SessionStart` or
  `Setup` lifecycle events (Python #1336, `aada024`).
- Document session-history behavior, the external CLI requirement, and
  commands for regression, race, fuzz, and benchmark testing.

### Tests

- Add regression coverage for completion permutations, terminal parallel
  turns, timestamp ordering and ties, missing parents, source/ID fallback,
  ambiguous call IDs, agent isolation, deduplication, malformed metadata,
  sequential chains, and pagination.
- Add filesystem/SessionStore and subagent integration tests, a deterministic
  real-subprocess wire/mirroring/read-back test, a fuzz target, and an
  allocation-reporting benchmark.
- The subprocess test does not require API credentials; authenticated
  Claude API end-to-end testing is separate.

### Compatibility

- No public API removals, new dependencies, or Go version-floor changes.
- Session-history pagination can shift because previously missing messages
  are now returned. Consumers should use message UUIDs for stable identity.
- The Go SDK still requires an externally installed Claude Code CLI.
  Python v0.2.176 bundles CLI v2.1.316; Go does not bundle a CLI.

### Upstream Synchronization

Baseline recorded before updating:

| SDK | Version | Commit |
| --- | --- | --- |
| Python | v0.2.166 | `65a6676344ca793a09843f2c9b150da50668d2e2` |
| Go | v0.2.166 | `fcec491f88e8746500d988563647c82a85c559ab` |

Python was updated to `2146f9d8985513053e904b13200c8f744b36785a`
(v0.2.176). All **40 intervening commits** were reviewed (15 CLI updates,
20 release/changelog commits, two SDK/documentation changes, and three CI changes):

- SDK behavior and option documentation: ported above.
- Bundled CLI updates from v2.1.299 to v2.1.316: not applicable to Go,
  which uses an external CLI.
- Hash-pinned wheel build tooling (#1415), PyPI trusted publishing (#1418),
  and the PyPI quota guard increase to 150 GiB (#1455): Python packaging/CI
  only; not applicable to Go modules.
- SDK version bumps and generated changelog entries: reflected in the Go
  version and this consolidated release.

**Full changelog**:
[Go v0.2.166...v0.2.176](https://github.com/ProjAnvil/claude-agent-sdk-golang/compare/v0.2.166...v0.2.176)
· [Python baseline...target](https://github.com/anthropics/claude-agent-sdk-python/compare/65a6676344ca793a09843f2c9b150da50668d2e2...2146f9d8985513053e904b13200c8f744b36785a)

## [0.2.166] - 2026-10-14

Port of Python SDK v0.2.166. Of the eight commits since v0.2.165, three
carried SDK changes — the two hook/types feature commits and the sandbox
`ignoreViolations` type fix — and the rest were bundled-CLI version bumps
and release housekeeping (not applicable: the Go SDK does not bundle a CLI).

### Added

- **Typed hook-specific outputs and missing hook input fields (#1331)**:
  the `HookOutput.HookSpecificOutput` payload is now typed for every hook
  event, mirroring the Python SDK's `HookSpecificOutput` union at v0.2.166.
  New with #1331: `UserPromptExpansionHookSpecificOutput`,
  `PostToolBatchHookSpecificOutput`, `StopHookSpecificOutput`,
  `SubagentStopHookSpecificOutput`, `PermissionDeniedHookSpecificOutput`,
  `PreModelSwitchHookSpecificOutput`, `PostModelSwitchHookSpecificOutput`,
  `ElicitationHookSpecificOutput`, `ElicitationResultHookSpecificOutput`,
  `CwdChangedHookSpecificOutput`, `FileChangedHookSpecificOutput`,
  `WorktreeCreateHookSpecificOutput` (its `WorktreePath` is required), and
  `MessageDisplayHookSpecificOutput`; `UserPromptSubmitHookSpecificOutput`
  gains `sessionTitle` and `suppressOriginalPrompt`, and
  `SessionStartHookSpecificOutput` gains `initialUserMessage`,
  `sessionTitle`, `watchPaths`, and `reloadSkills`. The remaining members of
  the union — `PreToolUse`, `PostToolUse`, `PostToolUseFailure`,
  `Notification`, `SubagentStart`, `PermissionRequest` — predate #1331 in
  Python but had no typed form in Go; they are included so the Go surface
  matches the union. Each struct marshals with its `hookEventName`
  discriminator stamped (the Go analogue of Python's `Literal[...]` keys, so
  an output can never carry a mismatched event name), and
  `HookSpecificOutputMap` converts any of them into the map
  `HookOutput.HookSpecificOutput` expects. New decision/action literal
  types: `HookPermissionDecision` (allow/deny/ask/defer),
  `ModelSwitchPermissionDecision` (allow/deny/ask), and
  `ElicitationAction` (accept/decline/cancel).
  Hook inputs gain the optional fields the CLI sends but the SDK dropped:
  `HookInput.PromptID`, `Effort` (`*HookEffort` — reasoning effort in
  effect for the turn), `DurationMS` (tool time excluding permission-prompt
  and hook time), `LastAssistantMessage`, `BackgroundTasks`
  (`[]BackgroundTaskSummary`), and `SessionCrons` (`[]SessionCronSummary`).
  Python passes the raw hook input dict to callbacks verbatim, so its
  commit is typing-only; Go whitelists fields, so these are also plumbed
  through the internal hook_callback dispatch and both public hook
  conversions (`Query` and `ClaudeSDKClient`). Ported from Python SDK #1331
  (v0.2.166, commit `a8e7ce3`).
- **`SystemInitData` for the init system message payload (#1332)**: the
  `system`/`init` frame — the richest frame the CLI sends — is now typed.
  `SystemInitData` describes `SystemMessage.Data` for `subtype == "init"`
  with the same key names as on the wire (`uuid`, `session_id`, `agents`,
  `apiKeySource`, `betas`, `claude_code_version`, `cwd`, `tools`,
  `mcp_servers`, `model`, `permissionMode`, `slash_commands`,
  `terminal_slash_commands`, `output_style`, `skills`, `plugins`,
  `plugin_errors`, `fast_mode_state`, `fast_mode_disabled_reason`,
  `capabilities`), with nested `SystemInitMcpServer`, `SystemInitPlugin`,
  and `SystemInitPluginError` types and the `FastModeState` /
  `FastModeDisabledReason` literals (open set — newer CLIs may send values
  not listed). Python needs only a `cast` because its TypedDicts are dicts
  at runtime; Go's payload is a map, so the new
  `ParseSystemInitData(msg.Data)` narrows it. The parser is unchanged and
  still returns a plain `*SystemMessage` for init frames (a test pins
  that). Ported from Python SDK #1332 (v0.2.166, commit `033b8ed`).

### Fixed

- **In-flight task ledger capped at 10,000 entries**: a CLI emitting
  unbounded `task_started` frames of a deferring type (`local_agent` /
  `local_workflow`) with no terminal frame grew the ledger — and with it the
  SDK's memory — without bound, and both the run-end decision and the run-end
  ceiling stand down while the ledger is non-empty, so the run never ended
  (Python shares this weakness). Entries past the cap are no longer tracked;
  a one-time warning is logged and an overflow flag makes `maybeEndRun` and
  `endRunAtCeiling` treat the (now unreliable) ledger as empty, so the run
  may end early rather than never. Below the cap, stand-down behavior is
  unchanged.
- **`hookCallbacks` map now synchronized on the query mutex**: registration
  (during `Initialize`) and lookup (from the read loop's hook_callback
  handler) could race, since the read loop starts before the initialize
  handshake. Both sites now hold `q.mu` (registration still completes before
  the initialize request is written, as in Python's synchronous registration);
  lookups snapshot the callback under the lock and invoke it outside. An
  unknown callback ID already answers the CLI with an error
  control_response — never a crash, never silence.
- **`CanUseTool` returning nil / typed-nil no longer kills the process**:
  the public-to-internal result conversions returned `(nil, nil)` for
  unsupported results, and the handler's `IsAllow()` call panicked in a
  goroutine with no recover. All three layers (both conversion sites and the
  internal handler) now turn a nil, typed-nil, or unsupported result into an
  error control_response sent back to the CLI — no panic, and no deny is
  synthesized (Python parity).
- **Unknown / duplicate control responses no longer stall the read loop**:
  a response whose `request_id` matches no pending request was already
  skipped, but a duplicate for a resolved ID blocked forever on the full
  1-buffered channel. The pending entry is now removed on first delivery
  (duplicates become unknown) and the delivery send is non-blocking. The
  `rawMessages` (Query) and `messages` (subprocess transport) forwarding
  sends are also guarded by the close signal, so `Close()` releases a
  read goroutine parked on a full channel instead of leaking it
  (one leaked goroutine per abandoned query before).
- **`--system-prompt-file` passed as `--system-prompt-file=<path>`**: the
  equals form always binds the value to the flag, so a dash-leading path can
  never be reparsed as a separate CLI flag — the same hardening policy as
  `--resume=` and `--session-id=` (Python passes this flag as two tokens;
  the equals form is this repo's stricter policy).
- **`SandboxSettings.IgnoreViolations` typed as a command-pattern map
  (#1380)**: it was a struct with `File`/`Network` string-slice fields, but
  the CLI reads the key as a map from command substring (`"*"` for every
  command) to substrings of the violation text — so a `"file"` list applied
  only to commands whose text contains "file" (a `Makefile`, a `--file`
  flag), and strict callers couldn't express the working `"*"` shape at all.
  The type is now `SandboxIgnoreViolations map[string][]string` (matching
  the CLI settings schema `Record<string, string[]>` and the TypeScript
  SDK), in both `claude.SandboxSettings` and `transport.SandboxSettings`;
  the value reaches the CLI unchanged through `--sandbox`. A compile error,
  not a silent change, forces callers off the old struct fields. Ported
  from Python SDK #1380 (v0.2.166, commit `f33ec2b`).
- **`Query()` hook callbacks now receive the full hook input**: the
  `createInternalQueryConfig` conversion mapped only a subset of
  `HookInput` fields (ToolUseID, Error, StopHookActive, the agent fields,
  etc. were dropped on the `Query()` path even though the `ClaudeSDKClient`
  path mapped them). It now maps every field, including the new #1331
  ones. (Pre-existing Go gap found while porting #1331.)

### Not Applicable

- Bundled Claude CLI version bumps (2.1.295 → 2.1.296 → 2.1.299) and the
  release/changelog chores of v0.2.166: the Go SDK does not bundle a CLI.

### Test Coverage

Statement coverage remains **≥95% in every library package** (root 97.2%,
`internal` 96.9%, `internal/transport` 98.2%):

- Port tests mirroring the new Python tests: the `SystemInitData` required/
  optional key sets, nested key sets, and fast-mode literals (including an
  unknown disabled-reason value staying representable); init frames still
  parsing to a plain `*SystemMessage` with `ParseSystemInitData` narrowing
  the verbatim `Data`; the key sets of all 21 hook-specific outputs (full
  and zero values), their distinct `hookEventName` discriminators, and the
  decision/action literal sets; the new hook input fields' JSON round-trips
  and the `BackgroundTaskSummary` / `SessionCronSummary` / `HookEffort` key
  sets; the new fields flowing through the internal `hook_callback`
  dispatch, the public client end-to-end, and the `Query()` conversion;
  `SandboxIgnoreViolations`' command-pattern JSON shape; and the
  command-pattern map reaching `--sandbox` unchanged
  (`test_sandbox_ignore_violations_passed_through` counterpart).

- `version.go` / `internal/transport/version.go`: bumped to `0.2.166`.
- Full suite: `go build ./...`, `go vet ./...`, `go test ./... -race -count=1`
  all clean.

## [0.2.165] - 2026-10-13

Port of Python SDK v0.2.143..v0.2.165 changes. Of the 22 tagged releases in
this range, four non-bump commits were reviewed: three required a Go port and
one was analyzed and explicitly ruled out (docstring-only). Bundled CLI version
bumps (2.1.238 → 2.1.294), packaging/CI chores, and changelog/release
housekeeping are not applicable — the Go SDK does not bundle a CLI.

### Added

- **System-prompt `snapshot` and `SystemPromptCustom` (#1268)**:
  `SystemPromptPreset.Snapshot` (`*bool`, omitted when nil) controls whether
  the session keeps the system prompt recorded on its first request (`true`,
  the default) or rebuilds it on every request (`false`). Requires Claude Code
  CLI 2.1.257+; before 2.1.265 a session with an `Append` or custom prompt
  recorded it only when `Snapshot` was true. The new `SystemPromptCustom` type
  and `ClaudeAgentOptions.SystemPromptCustom` carry the same wire meaning as a
  plain custom prompt string, but this form can also set `Snapshot`; the
  subprocess sends `--system-prompt=<prompt>` for it. When several system
  prompt fields are set, precedence is file > custom > plain string > preset
  append. The initialize request now carries `systemPromptSnapshot`, extracted
  only from the preset and custom forms with an explicit bool (older CLIs
  ignore unknown initialize fields, so the other forms omit it entirely).
  Ported from Python SDK #1268 (v0.2.153, commit `e773e44`).
- **`VerbatimPrompts` option (#1269)**: new `ClaudeAgentOptions.VerbatimPrompts`
  / `TransportOptions.VerbatimPrompts`. When on, every user frame the SDK
  writes — `Query()` string and channel prompts, client `Connect`/`Send`/
  `Query` — is stamped `client_composed: true`, so Claude Code 2.1.248+
  delivers prompts exactly as written instead of expanding them. There is no
  per-message opt-out (a caller-set `client_composed` value is overwritten),
  and caller maps are never mutated (`transport.StampUserMessage`
  shallow-copies). `ClaudeSDKClient` captures the option at `Connect` so a
  later-mutated options field cannot split a session's prompts. Ported from
  Python SDK #1269 (v0.2.158, commit `f7547d7`).
- **Best-effort CLI version probe**: `SubprocessTransport.Connect` now runs
  `<cli> -v` (bounded to 2s) and emits `slog.Warn` diagnostics when the
  resolved CLI predates `2.0.0` (unsupported) or — with `VerbatimPrompts` on —
  predates `2.1.248` (prompts are still expanded). All probe failures are
  swallowed; connect never fails because of the probe. The unsupported-version
  warning is pre-existing in the Python SDK; the probe itself is new plumbing
  for Go.
- **Run-end API on `internal.Query` (#1190)**: `RunEnded()` returns a channel
  closed when the run ends; `WaitForResultAndEndInput()` parks until the
  result has arrived and the session is idle (or the ceiling fires);
  `StreamInput(ch)` streams channel prompts through the query layer, stamping
  each via `StampUserMessage` (each prompt owes a run of its own; an empty or
  closed stream closes stdin immediately). `RunEndCeilingMS` parses
  `CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS` with the CLI's 10-minute default,
  `0` = no limit, and a `2^31-1` ms cap. Ported from Python SDK #1190
  (v0.2.160, commit `dbc975e`).
- **`CLAUDE_CODE_SDK_READS_SESSION_STATE` injection (#1279)**: the transport
  sets `CLAUDE_CODE_SDK_READS_SESSION_STATE=1` in the child env unless the
  caller named that variable (any letter case) in `Options.Env` or the
  inherited process env, so an explicit `"0"` opt-out is never clobbered; the
  SDK never sets `CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS`. In exchange, the CLI
  emits `session_state_changed` frames marked `sdk_host_only`, which the SDK
  now hides from the message stream — a caller opting into the emit variable
  via `Env` still sees the unmarked frames.

### Changed

- **stdin stays open until the session reports `idle` (#1190)**: the public
  `Query()` and `ClaudeSDKClient` paths are rewired onto `internal.Query`'s
  run-end state machine — one place that sees every frame. For string
  prompts, `Query()` now spawns `WaitForResultAndEndInput`: stdin closes once
  the result has arrived and the session gone idle when the session has
  bidirectional needs (hooks, `CanUseTool`, SDK MCP servers — the cases where
  the CLI sends follow-up control requests after a result), and right after
  the prompt write otherwise; previously stdin closed on the first result
  with no in-flight tasks, which cut off mid-turn follow-ups. Channel prompts
  are rerouted through `Query.StreamInput` (the transport receives a
  pre-closed placeholder channel so its own drain is a no-op).
  `ClaudeSDKClient.Connect` reroutes channel prompts the same way; its string
  prompts still do not spawn the waiter, since the public client closes stdin
  on `Close()`. With a channel prompt, `ClaudeSDKClient` now closes stdin at
  the end of the last prompt's run (Python parity; previously the client
  never closed stdin on channel drain), so a `Send()` after the prompt
  channel is closed returns a write error, same as Python. A main-thread
  assistant/stream_event frame reopens the run and
  stops the ceiling timer, and a reader exit marks the run final so waiters
  never stall. The public-package task lifecycle tracker is deleted in favor
  of the internal ledger. Ported from Python SDK #1190 (v0.2.160, commit
  `dbc975e`).

### Fixed

- **Streaming client never sent `ExcludeDynamicSections`/`Skills`**: the
  client's inline internal query config omitted both fields (the Python client
  always sends them), so `Options.ExcludeDynamicSections` and `Options.Skills`
  silently did nothing for `ClaudeSDKClient` sessions. Both are now wired
  alongside the new `systemPromptSnapshot` field and captured once at connect
  time. (Pre-existing Go gap found while porting #1268.)
- **`Query.Close` now wakes parked run-end waiters**: closing marks the run
  final and ends it (under the query mutex, after the ceiling timer is stood
  down), so a waiter parked in `WaitForResultAndEndInput`/`StreamInput` wakes
  even when the read loop is stuck mid-forward — mirroring Python's close
  cancelling its child tasks. The trailing `EndInput` on a closed transport is
  a harmless no-op.

### Not Ported (analyzed, ruled out)

- **#1293 docstring-only alignment (commit `5889056`)**: Python documentation
  updates (permission_mode `auto`, `RateLimitInfo.allowed`, env/settings/
  `mcp_servers` merge notes); the Go SDK already has the corrected facts
  (`PermissionModeAuto`, `RateLimitStatusAllowed` exist).
- e2e test fixes (thinking deltas, model pinning, haiku alias) and
  CI/packaging work: Python infrastructure only.

### Test Coverage

Statement coverage remains **≥95% in every library package** (root 97.2%,
`internal` 96.9%, `internal/transport` 98.7%):

- Port tests mirroring the new Python tests: snapshot flag JSON emission and
  precedence (file > custom > string > preset append), `systemPromptSnapshot`
  extraction, verbatim stamping at every write site (string, channel, client
  Connect/Send/Query) with caller-map non-mutation, the CLI version probe
  (unsupported / verbatim-too-old / unparseable-output / probe-error
  swallow), `CLAUDE_CODE_SDK_READS_SESSION_STATE` injection with the
  case-insensitive opt-out, `sdk_host_only` frame hiding, the run-end state
  machine (idle-after-result, per-prompt reopen, ceiling default/0/cap and
  the env override, close waking waiters), and a stand-in-CLI subprocess
  suite (`run_end_subprocess` port) driving `Query()` end-to-end over a POSIX
  `sh` fake CLI: follow-up hook answered on stdin after the result, marked
  state frames hidden, caller opt-in seeing unmarked frames, and the ceiling
  closing stdin when idle never comes.

- `version.go` / `internal/transport/version.go`: bumped to `0.2.165`.
- Full suite: `go build ./...`, `go vet ./...`, `go test ./... -race -count=1`
  all clean.

## [0.2.143] - 2026-08-24

This release ships two bodies of work: **(A)** the port of Python SDK
v0.2.132..v0.2.143, and **(B)** Go-only feature work (below) that puts the
in-process MCP support on `github.com/modelcontextprotocol/go-sdk` (v1.7.0),
closing the last 1:1-port gap with the Python SDK —
`McpSdkServerConfig["instance"]` being a real MCP server users can
hand-build.

### Added (Go-only: real MCP types via go-sdk)

- **`MCPSdkServerConfig.Instance *mcp.Server`**: the previously opaque
  `Instance interface{}` is now a real `*mcp.Server`
  (`github.com/modelcontextprotocol/go-sdk/mcp`). `CreateSdkMcpServer` keeps
  its signature and populates `Instance` with a factory-built server, and
  users may instead assign a hand-built `*mcp.Server` directly: resources,
  prompts, and custom methods then reach the CLI verbatim over the control
  channel, at full go-sdk fidelity. Additive for users of
  `CreateSdkMcpServer`; code that type-asserted `Instance` to
  `*internal.MCPServer` must switch to the `*mcp.Server` value.
- **New dependency**: `github.com/modelcontextprotocol/go-sdk` v1.7.0
  (plus its transitive modules: `jsonschema-go`, `golang-jwt/jwt`,
  `segmentio/encoding`, `oauth2`, `x/tools`, `uritemplate`, `x/time`,
  `go-cmp`).

### Changed (Go-only: real MCP types via go-sdk)

- **SDK MCP bridge rewritten over go-sdk's in-memory transport**
  (`internal/sdk_mcp_bridge.go`): the hand-rolled JSON-RPC dispatch is
  replaced by one `*mcp.Server` session per server over
  `mcp.NewInMemoryTransports()`, with pending-waiter response routing —
  mirroring Python's `SdkMcpBridge` (#1218) one architectural level up.
  Factory wire semantics are preserved via a receiving middleware on the
  factory-built server: `initialize` echoes the client's `protocolVersion`
  with capabilities `{"experimental": {}, "tools": {"listChanged": false}}`,
  `tools/list`/`tools/call` keep the exact payloads (annotation spellings,
  `maxResultSizeChars` in `_meta`, `isError` always present, content
  conversion, validation, panic mapping), and `resources/*`/`prompts/*` on a
  tools-only factory server are refused with `-32601`. go-sdk's own result
  marshaling cannot express these (`isError` is `omitempty`, tool
  annotations always carry hint defaults), so the middleware renders those
  payloads itself; every other method is dispatched by go-sdk.
  Server-initiated traffic is handled like Python: `ping` answered with
  `{}`, other server→client requests refused with `-32601` ("... is not
  supported for SDK servers"), server→client notifications dropped.
- **Bridge lifecycle is now per-`Query`**: bridge sessions own goroutines,
  so the package-level registry was replaced by a registry on the `Query`
  that `Close` drains (bounded 5s grace, mirroring Python's
  `SHUTDOWN_GRACE_SECONDS`, then abandon).

### Behavior deltas (wire-visible, go-sdk-legitimated)

- The MCP handshake is now enforced: requests other than
  `initialize`/`ping` sent before `initialize` are refused instead of being
  served (the CLI always initializes first, so real sessions are
  unaffected).
- `initialize` protocol negotiation follows go-sdk: a client
  `protocolVersion` go-sdk does not support now negotiates to the latest
  legacy version instead of being echoed verbatim; supported versions
  (including `2024-11-05`, `2025-03-26`, `2025-06-18`) are echoed as
  before, and a missing `protocolVersion` still defaults to `2024-11-05`.
- A repeated `initialize` on a live session is answered from the first
  handshake's result (go-sdk rejects duplicate handshakes; the CLI
  re-initializes SDK servers at turn starts). In-flight calls are
  undisturbed.
- The `-32601` error for `resources/*`/`prompts/*` on a tools-only factory
  server now carries go-sdk's message text (`method not found: "<method>"`)
  instead of `Method '<method>' not found`; the code is unchanged.
- Integral numbers on the wire now decode as Go `int` inside the SDK
  (JSON round-trips make every number a `float64`; re-marshaling renders
  integral floats identically, so the CLI-facing bytes are unchanged).

---

**(A)** Port of Python SDK v0.2.132..v0.2.143 changes. Of the 11 tagged releases in
this range, nine non-bump commits were reviewed: all nine were ported (one,
#1218, partially — see "Not Ported"). Bundled CLI version bumps
(2.1.225 → 2.1.238) and changelog/release housekeeping are not applicable —
the Go SDK does not bundle a CLI.

### Added

- **`ConversationResetMessage` (#1196)**: the CLI's `conversation_reset` frame now parses into a dedicated message type with `NewConversationID`, `UUID`, and `SessionID`, letting applications detect when a `/clear` or other transcript-discarding flow resets the conversation mid-session. This widens the `Message` union — exhaustive switches need a new case. Ported from Python SDK #1196 (v0.2.137, commit `54dd3b4`).
- **Message origin on `UserMessage` and `ResultMessage` (#1199)**: new `Origin` field surfaces why a turn was initiated — distinguishing application-submitted prompts (`"human"`) from background-task notifications, scheduled triggers, peer messages, and other session-injected turns. New exported types: `MessageOrigin` (pass-through map with `Kind()`/`Subkind()` accessors), `MessageOriginKind`, `TaskNotificationOriginSubkind`. Ported from Python SDK #1199 (v0.2.137, commit `d48fa33`).
- **`ResumeSessionAt` / `ResumeDropsTurn` options for truncating resume (#1198)**: fork a session at an earlier transcript entry (`--resume-session-at=<uuid>`) and validate that only entries from a specific turn are discarded (`--resume-drops-turn=<prompt uuid>`). Both are forwarded in equals form with the same Windows cmd-metacharacter rejection as `Resume`/`SessionID`; `ResumeDropsTurn` is a `*string` forwarded whenever non-nil — an empty string reaches the CLI and is rejected as malformed rather than silently disarming the guard. Ported from Python SDK #1198 (v0.2.137, commit `be2d0df`).
- **`ResultError` (#1205)**: when the CLI exits after a terminal error result, the SDK now returns a typed `ResultError` (embedding `ProcessError`) instead of a bare "exit code 1" error. Carries `Subtype`, `Errors`, `Result`, `APIErrorStatus`, `TerminalReason`, `SessionID`, and the raw `Data` payload so callers can branch on the failure reason without string matching. `IsResultError` works through wrapping; `IsProcessError` also matches `*ResultError` (mirroring the Python subclass relationship). Ported from Python SDK #1205 (v0.2.140, commit `90ab957`).
- **`CanUseTool` with `Query()` and string prompts (#1204)**: the permission callback no longer requires the streaming client — a new internal `configureCanUseTool` step auto-routes the permission prompt tool over stdio when a callback is set, and returns an error when `CanUseTool` is combined with `PermissionPromptToolName` (mutually exclusive). Ported from Python SDK #1204 (v0.2.140, commit `fcdae22`).
- **`ForwardSubagentText` option (#1206)**: forwards a subagent's text and thinking blocks as messages in the stream so consumers can render the full nested transcript (sent as the `forwardSubagentText` initialize capability). Matches the TypeScript SDK's `forwardSubagentText`. Ported from Python SDK #1206 (v0.2.140, commit `c97420c`).
- **Subagent transcript parentage (#1207)**: `GetSubagentMessages` and `GetSubagentMessagesFromStore` now recover `ParentToolUseID` from the subagent's metadata (`.meta.json` sidecar / synthetic `agent_metadata` entry, last wins), linking each subagent's messages to the Agent `tool_use` block in the parent session. `SessionMessage` also gains `ParentAgentID` for the spawning agent's id. Ported from Python SDK #1207 (v0.2.140, commit `2bbdce6`).
- **SDK MCP server full-fidelity JSON-RPC bridge (#1218)**: the hand-rolled MCP dispatch was replaced by a bridge (`internal/sdk_mcp_bridge.go`) mirroring mcp's own in-memory transport semantics: `initialize` echoes the client's `protocolVersion` and reports real capabilities; `ping` is answered; `resources/*` and `prompts/*` return `-32601` (tools-only server, exactly what the Python factory server answers); `notifications/cancelled` settles the in-flight request with `-32800`; request-id reuse in flight is refused; tool arguments are validated against `inputSchema` before the handler runs; tool results pass through with `isError` (camelCase, always present on success), `resource_link`/text-resource flattening, and panics mapped to `isError` results. New public API: `SdkMcpTool.Annotations`, `ToolBuilder.WithAnnotations`, and the `ToolAnnotations` alias — map-form annotations accept camelCase or snake_case hint names, and wire annotations carry only the four standard hints (`maxResultSizeChars` stays in `_meta`). Ported from Python SDK #1218 (v0.2.140, commit `0f005fa`).

### Fixed

- **Pending control requests receive the real error text on failed resume (#1198)**: when the CLI rejects a resume (nonexistent session, `--resume-drops-turn` guard failure) it prints an error result then exits 1 before answering `initialize`; pending control requests now fail fast with the `Claude Code returned an error result: ...` text instead of a bare "exit code 1" (or hanging until timeout).
- **`settings.json` seeded into the temp config dir on `SessionStore` resume (#1197)**: resume now copies `settings.json` and `cowork_settings.json` alongside the credentials (stripping `enabledPlugins`/`extraKnownMarketplaces`/`env.CLAUDE_CONFIG_DIR`), preserving `apiKeyHelper` auth, user hooks, env vars, and permissions. Previously hosts authenticating solely via `apiKeyHelper` failed with "Not logged in" on resume. Seed files that are directories/FIFOs/unreadable are skipped with a warning instead of aborting the resume. Ported from Python SDK #1197 (v0.2.137, commit `b4d65f5`).
- **Trailing stream errors no longer lost in `Query`**: the read loop forwards errors before closing the message channel, but the main `select` could observe the close first and drop the error; the loop now drains `Errors()` non-blockingly at stream end.
- **Test-suite livelock in `internal/transport`**: the `setupTestTransport` cleanup drain loop spun forever once `readStdout` closed both channels (receive on a closed channel always won over `default:`); it now checks the channel-closed flag.

### Breaking

- **SDK MCP wire semantics**: unknown tools and handler errors are now `isError` tool results (matching the Python SDK and real mcp servers) instead of JSON-RPC `-32601`/`-32603` errors; tool-result content is normalized (`is_error` → `isError`, `resource_link`/text resources flattened to text, unknown/binary content dropped with a warning); wire annotations are camelCase-only. Callers that matched on the old JSON-RPC error codes for tool failures should check `isError` results instead.
- The `Message` union gained `ConversationResetMessage` — exhaustive switches over `Message` need a new case.

### Not Ported (analyzed, ruled out)

- **#1218 mcp 1.x/2.x compatibility shim (`_mcp_compat.py`)**: the Go SDK has no mcp library dependency — its in-process MCP server is hand-rolled Go, so per-major-version compat has no equivalent. Hand-built `mcp.server.Server` pass-through and server-lifespan semantics are likewise N/A (Go MCP servers are factory funcs + handlers). The user-visible wire behaviors were ported (see above).
- **Python `stream_input` "prompt iterable raised → close stdin" guard (#1204)**: Go channel prompts cannot raise, and Go's transport never closes stdin early, so no equivalent exists or is needed. Go's one-shot `Query` already holds stdin open until a result with no in-flight tasks — strictly stronger than the Python `wait_for_result_and_end_input` fix.

### Test Coverage

Statement coverage is now **≥95% in every library package** (root 97.3%, `internal` 99.9%, `internal/transport` 98.8%), up from 77.5%/88.7%/84.7% before this release:

- Port tests mirroring the new Python tests: conversation_reset parsing, origin parsing (all kinds/subkinds/malformed), `ResultError` payload/normalization/wrapping, `--resume-session-at=`/`--resume-drops-turn=` argv + Windows metacharacter rejection + empty-string forwarding, typed-error wiring (incl. pending-initialize fast fail), `configureCanUseTool` (mutual exclusion, stdio routing), `forwardSubagentText` initialize capability, settings seeding (BOM, overflow float, FIFO/unreadable seeds), subagent parent-id recovery (sidecar + store metadata, last-wins), and the full SDK MCP bridge suite (handshake, cancellation, id reuse, argument validation, content conversion, annotations spellings).
- New `coverage_*_test.go` files across all three packages covering pre-existing gaps: every control-protocol method (`GetServerInfo`/`Interrupt`/`SetModel`/`StopTask`/etc.), `Client.Connect`/`Send`/`Close` paths, `Query` lifecycle paths, session listing/fork/import/mutation paths, resume candidate loading, transport Connect/Write/streamInput/readStdout/Close escalation, and the mirror batcher's retry/overflow/flush paths. Windows-only branches are exercised through the existing `goos` test seam where possible; the remaining uncovered lines are provably unreachable on POSIX (home-dir failure, never-erroring `canonicalizePath`, closed-channel arms nothing can close).

- `version.go` / `internal/transport/version.go`: bumped to `0.2.143`.
- Full suite: `go build ./...`, `go vet ./...`, `go test . ./internal ./internal/transport -race` all clean.

## [0.2.132] - 2026-08-07

Port of Python SDK v0.2.120..v0.2.132 changes. Of the 12 tagged releases in
this range, seven non-bump commits were reviewed: six required a Go port and
one was analyzed and explicitly ruled out. Bundled CLI version bumps
(2.1.212 → 2.1.224) and changelog/release housekeeping are not applicable —
the Go SDK does not bundle a CLI.

### Security

- **`--resume` / `--session-id` now passed as a single `--flag=value` argv token (#1123)**: the CLI declares `--resume` with an *optional* value, so in the two-token form a dash-leading value (e.g. `Resume: "--version"`) is not bound to the flag and is instead parsed as an independent CLI flag — an argv-level flag injection for applications that route untrusted input into `Resume` / `SessionID`. The equals form always binds the value; the CLI then rejects a dash-leading value as an invalid session ID, which is the desired behavior. Ported from Python SDK #1123 (v0.2.121, commit `347a1cb`).
- **Refuse to spawn `.bat`/`.cmd` CLI scripts on Windows (#1127)**: on Windows installs without a bundled `claude.exe`, CLI discovery can resolve npm's `claude.cmd` batch shim. Windows runs batch scripts by rewriting the spawn into `cmd.exe /c ...`, and cmd.exe re-parses the whole command line — Go's `os/exec` quotes for the MSVCRT argv rules only, so cmd.exe metacharacters inside an argument value (a `--resume` session title, `--mcp-config` JSON, a system prompt) reach cmd.exe unescaped and can execute injected commands (the "BatBadBut" class, CVE-2024-27980). No reliable escaping for cmd.exe exists, so `Connect` now refuses `.bat`/`.cmd` paths with a `CLIConnectionError` pointing at the alternatives (the native installer `irm https://claude.ai/install.ps1 | iex`, or an explicit `TransportOptions.CLIPath` to a `claude.exe`). The extension check classifies every path component with plain string logic (trailing dot/space stripping, NTFS alternate-data-stream specs, drive-relative paths, bare `.cmd` — the same normalization Rust applied for CVE-2024-24576). CLI discovery on Windows now prefers a native `claude.exe` over a shim PATH hit, probes only `~/.local/bin/claude.exe` as a fallback location, and the not-found error recommends the native installer instead of npm. Ported from Python SDK #1127 (v0.2.124, commit `879e920`).
- **Windows-only rejection of cmd.exe metacharacters in `Resume` / `SessionID` (#1127)**: defense in depth — on Windows these values now reject `& | < > ^ % ! "` and CR/LF at `Connect`, keeping them inert even if a cmd.exe hop is ever reintroduced between the SDK and the CLI. POSIX behavior is unchanged.
- **`ExtraArgs` binds dash-leading values via `--flag=value` (#1127)**: in the two-token form a dash-leading value parses as a separate flag when the CLI declares the option with an optional value — the same injection class #1123 closed for `--resume`. Values not starting with `-` and bare flags are unchanged.
- **Skill names in `Options.Skills` are validated before reaching `--allowedTools` (#1145)**: the CLI splits that value into permission rules on commas and spaces outside parentheses, and its tokenizer honors no escape sequences, so a name carrying a delimiter cannot round-trip. The transport now fails closed at `Connect`, rejecting parentheses, commas, control characters (C0, DEL, C1), U+FEFF, empty names, invalid UTF-8, a literal `*` and wildcard suffixes (`:*`, ` *`), and shapes that parse but can never match — surrounding whitespace, a leading `/`, consecutive backslashes, and a trailing unpaired backslash. A bare string passed in place of a list (or any other type) now errors instead of being silently ignored, with a `Did you mean ['name']?` suggestion. Ported from Python SDK #1145 (v0.2.129, commit `cbed47d`).

### Breaking

- `Options.Skills`: `[]string{"plugin:*"}` and `[]string{"*"}` now return an error — use `"all"`, or a `Skill(...)` rule in `AllowedTools` for prefix matching. `[]string{" name"}` and `[]string{"/name"}` now error as well; both previously built a rule that could never match, so the skill was silently unavailable. A bare string other than `"all"` (e.g. `Skills: "my-skill"`) now errors — pass `[]string{"my-skill"}`.
- `ResultMessage.ModelUsage` is now typed as `map[string]ModelUsage` instead of `map[string]interface{}` (see below).

### Added

- **`ResultMessage.TerminalReason` (#1142)**: surfaces why the query loop ended (`"completed"`, `"max_turns"`, `"aborted_streaming"`, `"aborted_tools"`, etc.). A value of `"aborted_streaming"` or `"aborted_tools"` means the turn was cancelled via `Client.Interrupt`. Empty when the CLI did not report a terminal reason (older CLI versions, or a result that bypassed the query loop). Ported from Python SDK #1142 (v0.2.126, commit `07b46c6`).
- **`ModelUsage` struct (#1143)**: `ResultMessage.ModelUsage` is now `map[string]ModelUsage`, mirroring the TypeScript SDK's `ModelUsage` shape (camelCase JSON keys, passed through verbatim from the CLI's `modelUsage` field): `InputTokens`, `OutputTokens`, `CacheReadInputTokens`, `CacheCreationInputTokens`, `WebSearchRequests`, `CostUSD`, `ContextWindow`, `MaxOutputTokens`, plus `CanonicalModel` and `Provider` (emitted by newer CLI versions; give callers a stable key for their own rate-table lookups across provider-specific model ids and aliases). Ported from Python SDK #1143 (v0.2.126, commit `9c27ca8`).

### Fixed

- **Stdin no longer closed on a result frame while tasks are in flight (#1103)**: a `result` frame marks the end of one *turn*, not the end of the *run* — a background task keeps running past it and still needs stdin for hook and SDK-MCP control responses. `Query` previously closed stdin on the first result frame, which broke a still-running subagent's SDK-MCP tool calls ("Stream closed") and silently bypassed its PreToolUse hooks. The SDK now tracks in-flight tasks from the `task_started` / `task_notification` / terminal `task_updated` lifecycle frames (only `local_agent` / `local_workflow` — types that reliably reach a terminal status — so background shells and monitors cannot hang the query) and only treats a result frame as run-ending when no tasks are in flight. With no background tasks, behavior is unchanged. Ported from Python SDK #1103 (v0.2.127, commit `e6e07f1`).
- **Concurrent `exec.Cmd.Wait` calls raced in `SubprocessTransport.Close`**: both `readStdout`'s teardown and `Close`'s graceful-shutdown path called `process.Wait()`, and `os/exec.Cmd.Wait` is not safe for concurrent use (surfaced by `go test -race`). Reaping is now serialized through a helper that runs `Wait` exactly once and hands later callers the stored result; `Close` also no longer reads `process.ProcessState` concurrently with an in-flight `Wait`.

### Not Ported (analyzed, ruled out)

- **#1117 — `CLAUDE_CLI_VERSION` validation / build-script hardening**: Python packaging scripts only (`scripts/download_cli.py`, `scripts/update_cli_version.py`, CI workflows); the Go SDK has no CLI-download build scripts, so there is no equivalent attack surface.

### Test Coverage

- `internal/transport/subprocess_security_test.go` (new): ~70 cases mirroring the new Python `tests/test_transport.py` coverage — `--resume=--evil` / `--session-id=-r` single-token regression (#1123); batch-path classification table (`claude.cmd:stream`, `claude:evil.cmd`, `C:claude.cmd`, bare `.cmd`, `claude.cmd\...\..`, trailing dots/spaces) with refusal before any spawn, Windows CLI discovery preferring a native exe, cmd.exe metacharacter rejection, `ExtraArgs` dash-leading value binding (#1127); parametrized skill-name rejection/acceptance tables and bare-string `Did you mean` errors (#1145). Windows branches are exercised through a `goos` test seam so they run on POSIX CI.
- `internal/transport/subprocess_extended_test.go`, `subprocess_test.go`: existing `--resume` / `--session-id` argv expectations updated to the equals form.
- `parser_test.go`: `TestParseResultMessageWithTerminalReason`, `TestParseResultMessageMissingTerminalReason` (#1142), and typed-field assertions in `TestParseResultMessageWithModelUsage` (#1143).
- `query_test.go`: `TestTaskLifecycleTracker` (add / non-deferring-type ignored / non-terminal keeps / terminal discards via both `task_notification` and `task_updated` / unknown-id / missing-id), `TestResultWithInflightTaskKeepsStdinOpen` (parametrized over both drain frames), and `TestResultWithNoInflightTasksClosesStdin` (unchanged behavior) (#1103).
- `version.go` / `internal/transport/version.go`: bumped to `0.2.132`.
- Full suite: `go build ./...`, `go vet ./...`, `go test ./...` all clean.

## [0.2.120] - 2026-07-16

Port of Python SDK v0.2.110..v0.2.120 changes. Of the 10 tagged releases in
this range, six non-bump commits were reviewed: two required a Go port and
four were analyzed and explicitly ruled out. CLI version bumps (2.1.202 →
2.1.211) and changelog/release housekeeping are not applicable — the Go SDK
does not bundle a CLI.

### Added

- **`can_use_tool` shadowed advisory warning (#1081)**: `can_use_tool` is only consulted when the CLI's permission ladder lands on "ask". `bypassPermissions`, or an `allowed_tools` entry that allows a whole tool (`"Read"`, `"Read()"`, `"Read(*)"`), auto-approves the call earlier in the ladder and the callback never runs — a silent security footgun (documented cases of path-jailing callbacks being bypassed). The SDK now emits a single `slog.Warn` advisory at `Query()` start and `ClaudeSDKClient.Connect()` when the callback is set alongside a visibly-shadowing option. `skills:"all"` is treated as injecting a bare `"Skill"` (shadows); `skills:[]string{...}` injects `Skill(name)` specifiers (does not shadow). Advisory only — it never blocks or returns an error. Ported from Python SDK #1081 (v0.2.111, commit `7968c40`).

### Fixed

- **Non-dict content block now raises `MessageParseError` (#1058)**: `ParseContentBlocks` previously `continue`d past a content block that was not a JSON object (e.g. a bare string or number inside the `content` array), silently dropping it. It now returns `MessageParseError` naming the offending Go type, matching Python #1058's "expected dict, got X". The `assistant` branch already rejected a bare-string `content` via its `[]interface{}` type assertion; that behavior is now locked in by tests. Ported from Python SDK #1058 (v0.2.111, commit `d47b180`; previously deferred at v0.2.110 where the parity gap was first noted).
- **`CLAUDE_AGENT_SDK_VERSION` env var was stale**: `internal/transport/version.go` still held `"0.2.87"` after the v0.2.110 port (only the top-level `version.go` was bumped), so the CLI received `CLAUDE_AGENT_SDK_VERSION=0.2.87`. Both constants are now `0.2.120`, and the existing code comment reminds that the two must stay in sync.

### Not Ported (analyzed, ruled out)

- **#1083 — NDJSON line framing**: Python's `anyio.TextReceiveStream` yields chunks (up to 64KiB), and treating each chunk as a line stripped whitespace at the seam — including inside JSON string values. Go reads stdout/stderr with `bufio.Scanner` (ScanLines), which frames by line natively; `strings.TrimSpace` then runs on a complete line and cannot eat interior whitespace. No change needed.
- **#1082 — zombie CLI children**: Python's async `close()` was not cancellation-safe; a `CancelledError` propagated past the terminate/kill escalation and leaked the child. Go's `Close()` is synchronous (uncancellable) and runs the full `wait(5s) → SIGTERM → wait(5s) → Kill` chain; the subprocess is also created with `exec.CommandContext`, which auto-kills on ctx cancel. No orphan is possible under either path.
- **#1084 — e2e stderr test fix**: CI test-infra fix (clean cwd / trust workspace); the Go SDK has no equivalent e2e suite.
- **#1116 — Slack notification workflow**: `.github/workflows/` change; the Go SDK ships no GitHub Actions workflows.

### Test Coverage

- `types_test.go`: +4 tests for non-dict content block handling — `ParseContentBlocks` raises on string/number/bool/nil blocks (parametrized), aborts parse even after a preceding valid block, assistant string-content raises, and both `user`/`assistant` branches raise on a non-dict block.
- `warnings_test.go` (new file): +14 tests covering `wholeToolAllowed` (table-driven), `canUseToolShadowedMessage` (bypass precedence, dedupe/order preservation, specifiers-not-shadowed, none), and `warnIfCanUseToolShadowed` (nil opts, no callback, no shadow, bypass, whole-tool entry, skills="all" injects Skill, skills list does not, no options mutation). Captures `slog` output via a test handler to assert emission and silence.
- `version.go` / `internal/transport/version.go`: bumped to `0.2.120`.
- Total: 733 tests passing across all packages.

## [0.2.110] - 2026-07-01

Port of Python SDK v0.2.88-v0.2.110 changes. Of the 83 commits in this range,
exactly one is a functional change requiring a Go port; the remainder are CLI
version bumps (32), changelog/release housekeeping (46), a Python-only
`anyio`/`trio` async-backend port (#990), a Python dependency pin (#1028), and
Python test/CI infrastructure (#1018, #1021).

### Added

- **`TaskUpdatedMessage` typed lifecycle message**: The CLI emits `system`/`task_updated` events as a background task moves through its lifecycle. Previously these fell through to a generic `SystemMessage`; they are now parsed into a typed `TaskUpdatedMessage` (standalone struct with `TaskID`, `Patch`, `Status`, `SessionID`, `UUID`). Ported from Python SDK #1016 (v0.2.101, commit `141c37f`).
- **`TaskUpdatedStatus` type and constants**: `TaskUpdatedStatusPending` ("pending"), `TaskUpdatedStatusRunning` ("running"), `TaskUpdatedStatusPaused` ("paused"), `TaskUpdatedStatusCompleted` ("completed"), `TaskUpdatedStatusFailed` ("failed"), `TaskUpdatedStatusKilled` ("killed").
- **`TerminalTaskStatuses` shared set**: A `map[string]bool` spanning both task lifecycle vocabularies (`"completed"`, `"failed"`, `"stopped"` from `TaskNotificationMessage`, `"killed"` from `TaskUpdatedMessage`). Consumers tracking active task IDs should clear them on a terminal status from EITHER a `TaskNotificationMessage` or a `TaskUpdatedMessage`.

### Changed

- **Parser dispatch**: `parseSystemMessage` now routes the `task_updated` subtype to `parseTaskUpdatedMessage`. This parser is deliberately defensive and NEVER returns an error, mirroring Python's "parsing must never raise on a lifecycle event" intent (it diverges from the sibling task parsers, which raise `MessageParseError` on missing required fields). `Patch` defaults to a non-nil empty map when absent or non-dict; `Status` is read from `patch.status` (not `data.status`) and defaults to `""`.

### Deferred

- **#1058** (post-v0.2.110, unreleased on Python `origin/main`): hardens content-block parsing to raise `MessageParseError` on a non-dict block. Go is already crash-safe here but the parity gap (Go silently skips where Python now raises) is deferred to a future port so this release stays strictly at v0.2.110.

### Test Coverage

- `parser_test.go`: +8 tests for `TaskUpdatedMessage` parsing — terminal patch (`killed`), non-terminal (`running`), missing `patch` key, non-dict `patch` (string/slice/number/nil), `patch` without `status`, missing `task_id`/`uuid`/`session_id`, parametrized terminal statuses (`completed`/`failed`/`killed` plus `stopped` set membership), and `parseSystemMessage` dispatch yielding `*TaskUpdatedMessage` rather than a generic `*SystemMessage`.
- `version.go`: bumped `Version` from `"0.2.87"` to `"0.2.110"`.

## [0.2.87] - 2026-05-23

Port of Python SDK v0.1.77-v0.2.87 changes.

### Added

- **`EffortLevel` type alias and constants**: Added public `EffortLevel` type alias for effort string values with constants `EffortLevelLow`, `EffortLevelMedium`, `EffortLevelHigh`, `EffortLevelXHigh`, `EffortLevelMax`. Ported from Python SDK #951.
- **`Query.lastErrorResultText` error tracking**: When the CLI emits a result with `is_error=true` (e.g. `error_max_turns`, `error_during_execution`) and then exits non-zero, the trailing `ProcessError` is replaced with the structured error text from the result. Ported from Python SDK #918.
- **Stderr callback panic isolation**: The stderr read loop now recovers from panics in the user-provided `StderrCallback` per-line, so a failing callback does not silently drop every subsequent stderr line for the rest of the session. Ported from Python SDK #932.
- **`CancelledError` handling in mirror batcher**: The Go batcher already handled context cancellation gracefully via channel semantics; verified parity with Python SDK #931.

### Changed

- **`HookInput.PermissionSuggestions` type tightened**: Changed from `[]interface{}` to `[]map[string]interface{}` for type safety in both `internal/query.go` and `types.go`. Ported from Python SDK #955.
- **Error messages after error results are actionable**: Instead of the generic "command failed with exit code 1", consumers now receive messages like "Claude Code returned an error result: Reached maximum number of turns (60)".

### Test Coverage

- `types_test.go`: +2 tests for `EffortLevel` values and `HookInput.PermissionSuggestions` type.
- `internal/query_test.go`: +7 tests for ProcessError after error result (uses result error text, falls back to subtype, joins multiple errors, without result still surfaces, after success still surfaces, non-result message resets, session_state_changed does not reset).
- `internal/transport/subprocess_test.go`: +1 test for stderr callback panic isolation.
- `internal/callbacks_test.go`: +1 test for SimpleMirrorBatcher graceful close with pending items.
- Total: 640 tests passing across all packages.

## [0.1.76] - 2026-05-07

Port of Python SDK v0.1.73-v0.1.76 changes.

### Added

- **`DeferredToolUse`** struct and **`ResultMessage.DeferredToolUse`** field -- represents a tool use that was deferred by a PreToolUse hook returning decision "defer". The result message carries the deferred tool call so the caller can inspect it and decide whether to resume. Ported from Python SDK #865.
- **`ResultMessage.APIErrorStatus`** field (`*int`) -- surfaces the HTTP status code (e.g. 429, 500, 529) of the failing API call when `IsError` is true. Emitted by the CLI since v2.1.110. Safe to log (no message content). Ported from Python SDK #923.
- **`HookEventMessage`** type -- hook event emitted by the CLI when `IncludeHookEvents` is enabled. Arrives as `system` messages with subtype `hook_started` or `hook_response`. Implements the `Message` interface. Ported from Python SDK #917.
- **`ClaudeAgentOptions.IncludeHookEvents`** field -- when true, the CLI emits hook lifecycle events (PreToolUse, PostToolUse, Stop, etc.) into the message stream. Maps to the CLI's `--include-hook-events` flag. Ported from Python SDK #917.
- **`ClaudeAgentOptions.StrictMCPConfig`** field -- when true, only use MCP servers passed via `MCPServers`, ignoring all other MCP configurations (project `.mcp.json`, user/global settings, plugin-provided servers). Maps to the CLI's `--strict-mcp-config` flag. Ported from Python SDK #915.
- **`ToolPermissionContext`** new fields: `BlockedPath`, `DecisionReason`, `Title`, `DisplayName`, `Description` -- forwarded from the CLI's `can_use_tool` control request. The callback can now show users why they are being prompted and render richer permission prompts. Ported from Python SDK #909.
- **`permissionUpdateFromMap`** helper in internal/query.go -- deserializes `permission_suggestions` into proper `PermissionUpdate` instances with full field population (rules, behavior, mode, directories, destination). Previously suggestions were only partially deserialized (type only). Ported from Python SDK #920.
- **`HookOutput.Decision`** field documentation updated to include "defer" alongside "block".
- **`AgentDefinition.Effort`** and **`ClaudeAgentOptions.Effort`** comments updated to include "xhigh" (Opus 4.7 only; falls back to "high" on other models). Ported from Python SDK #914.
- Parser now handles `hook_started` and `hook_response` system message subtypes.
- Parser now extracts `deferred_tool_use` and `api_error_status` from result messages.
- Transport now passes `--strict-mcp-config` and `--include-hook-events` flags to the CLI.

### Test Coverage

- `parser_test.go`: +8 tests for `DeferredToolUse` parsing, `APIErrorStatus` parsing, `HookEventMessage` parsing.
- `types_test.go`: +5 tests for `DeferredToolUse` struct, `HookEventMessage` type, `ToolPermissionContext` new fields, `ResultMessage` new fields.
- `options_test.go`: +4 tests for `StrictMCPConfig` and `IncludeHookEvents` options.
- `internal/query_test.go`: +3 tests for permission context fields, `permissionUpdateFromMap` helper, and suggestion roundtrip.
- `internal/transport/subprocess_test.go`: +5 tests for `--strict-mcp-config`, `--include-hook-events`, and `--effort xhigh` flags.

## [0.1.73] - 2026-05-15

Port of Python SDK v0.1.65-v0.1.73 changes.

### Added

- **`SessionStoreFlushMode`** type alias and constants `SessionStoreFlushModeBatched` / `SessionStoreFlushModeEager` -- controls when transcript-mirror entries are flushed to the `SessionStore`. Ported from Python SDK #905.
- **`ClaudeAgentOptions.SessionStoreFlush`** field -- when `SessionStore` is set, controls the flush behaviour of the mirror batcher. Ported from Python SDK #905.
- **`SandboxNetworkConfig`** new fields: `AllowedDomains`, `DeniedDomains`, `AllowManagedDomainsOnly`, `AllowMachLookup`. Ported from Python SDK #893.
- **`session_resume.go`**: `sessionStoreWrapper`, `getProjectsDirFromEnv`, `buildMirrorBatcher` -- mirror batcher factory with proper projectsDir resolution. Ported from Python SDK #905.
- **Mirror batcher wiring in `client.go`**: `Connect()` now creates and wires `SimpleMirrorBatcher` when `SessionStore != nil`. `Close()` properly drains and closes the batcher. Fixes incomplete wiring from v0.1.65.

### Fixed

- **`parseSessionInfoFromLite`** (`sessions.go`): `created_at` is now extracted correctly when the first JSONL record lacks a timestamp field (e.g. `permission-mode` entries). Previously only the first line was scanned. Ported from Python SDK #904 / #907.


## [0.1.65] - 2026-05-01

Port of Python SDK v0.1.58–v0.1.65 changes.

### Added

- **`ErrNotImplemented`** sentinel error and **`BaseSessionStore`** struct — Go-specific additions for `SessionStore` implementors. Embed `BaseSessionStore` in a struct to get stub implementations for all interface methods that return `ErrNotImplemented`; override only the methods your adapter supports.
- **`ClaudeAgentOptions.LoadTimeoutMs`** — upper bound (in milliseconds, default 60 000) on `SessionStore.Load` / `ListSubkeys` calls during session resume materialisation. Prevents a slow store from blocking `Connect()` indefinitely.
- **`ListSessionsFromStore`** / **`GetSessionInfoFromStore`** / **`GetSessionMessagesFromStore`** — store-backed counterparts to the filesystem `ListSessions` / `GetSessionInfo` / `GetSessionMessages` functions. Ported from Python SDK v0.1.64 (#837).
- **`ListSubagentsFromStore`** / **`GetSubagentMessagesFromStore`** — store-backed counterparts to `ListSubagents` / `GetSubagentMessages`. Require the store to implement `ListSubkeys`. Ported from Python SDK v0.1.64 (#837).
- **`RenameSessionViaStore`** / **`TagSessionViaStore`** / **`DeleteSessionViaStore`** — store-backed counterparts to the filesystem `RenameSession` / `TagSession` / `DeleteSession` helpers. `DeleteSessionViaStore` silently skips WORM/append-only stores that return `ErrNotImplemented` from `Delete`. Ported from Python SDK v0.1.64 (#837).
- **`session_store_validation.go`**: `validateSessionStoreOptions` — validates `SessionStore`-related option combinations at `Connect()` time. Returns an error if `ContinueConversation` is set without an explicit `Resume` and the store does not implement `ListSessions` (required to resolve the latest session). Also forbids combining `EnableFileCheckpointing` with a store.
- **`session_resume.go`**: `MaterializedResume`, `materializeResumeSession`, `applyMaterializedOptions` — materialise a `SessionStore`-backed resume into a temporary `CLAUDE_CONFIG_DIR`, then clean it up after `Close()`. Supports both explicit `Resume` (UUID) and `ContinueConversation` (picks the most-recent non-sidechain session via `ListSessions`). Subagent transcripts are written via `ListSubkeys`/`Load`. Auth files are copied from the real config dir with the OAuth `refreshToken` field redacted. macOS Keychain credentials are read via `security find-generic-password` when `.credentials.json` is absent.
- **`client.go` session-store resume integration**: `Connect()` now calls `validateSessionStoreOptions` and, when a store + resume target is configured, calls `materializeResumeSession` before building the subprocess transport. `Close()` invokes the materialised resume's cleanup function to remove the temporary directory.
- **`ServerToolUseBlock`** and **`ServerToolResultBlock`** content block types, representing `server_tool_use` and `advisor_tool_result` content blocks respectively. Both implement the `ContentBlock` interface. `ParseContentBlock` now handles both types automatically.
- **`ServerToolName`** type alias (`string`) and constants: `ServerToolNameAdvisor`, `ServerToolNameWebSearch`, `ServerToolNameWebFetch`, `ServerToolNameCodeExecution`, `ServerToolNameBashCodeExecution`, `ServerToolNameTextEditorCodeExecution`, `ServerToolNameToolSearchRegex`, `ServerToolNameToolSearchBM25`.
- **`MirrorErrorMessage`** system message subtype — surfaces session-store errors from the CLI. Implements `Message`.
- **`SessionKey`**, **`SessionStoreEntry`**, **`SessionStoreListEntry`**, **`SessionSummaryEntry`**, **`SessionListSubkeysKey`** types for the session-store subsystem.
- **`SessionStore`** interface with `Append`, `Load`, `ListSessions`, `ListSessionSummaries`, `Delete`, `ListSubkeys` methods.
- **`ThinkingConfig.Display`** field — controls how thinking is displayed (e.g. `"summarized"`). Passed to the CLI as `--thinking-display <value>`.
- **`ClaudeAgentOptions.Skills`** field (`interface{}`) — accepts `nil`, `"all"`, or `[]string` of skill names. Controls which Claude Code Skills are enabled.
- **`ClaudeAgentOptions.SessionStore`** field — when set, `--session-mirror` is passed to the CLI; `transcript_mirror` frames from the CLI are routed to the store via `SimpleMirrorBatcher`.
- **`ListSubagents` / `GetSubagentMessages`** — read subagent transcripts stored in the sibling directory `<sessionID>/agent-<id>.jsonl`.
- **`session_store.go`**: `InMemorySessionStore` (thread-safe, in-process `SessionStore` implementation with summary sidecar), `ProjectKeyForDirectory`, `FilePathToSessionKey`.
- **`session_summary.go`**: `FoldSessionSummary` — incrementally updates a `SessionSummaryEntry` with set-once and last-wins field semantics.
- **`session_import.go`**: `ImportSessionToStore` — reads an existing session `.jsonl` file and appends all entries to a `SessionStore`.
- **`internal/mirror_batcher.go`**: `SimpleMirrorBatcher` — goroutine-based batcher that enqueues `transcript_mirror` frames and writes to a `SessionStore` with 3-retry logic and exponential backoff (200 ms / 800 ms between attempts). Adapters should dedupe by `entry["uuid"]` when present since a retried batch may partially overlap a prior partial write.
- **Parser**: `mirror_error` system message subtype now parsed into `*MirrorErrorMessage`.
- **Cascading session deletion**: `DeleteSession` now also removes the sibling subagent directory (same name without `.jsonl`) after deleting the main session file.

### Changed

- **Setting sources CLI flag format**: `--setting-sources` now uses `=` syntax (`--setting-sources=value`) instead of space-separated; empty slice emits `--setting-sources=` (flag is present, value is empty) — matches Python SDK 0.1.65 behaviour.
- **Skills in subprocess**: `applySkillsDefaults()` injects `Skill` (or `Skill(name)`) tools into `AllowedTools` and defaults `SettingSources` to `["user","project"]` when `Skills` is set and no explicit `SettingSources` was provided.
- **`PermissionModeDontAsk` documentation**: Corrected misleading comment — `dontAsk` denies unapproved tools (anything not pre-approved by allow rules); it does not bypass tool permission checks. Matches Python SDK v0.1.65 doc fix (#863).
- **`PermissionModeAuto` documentation**: Clarified that `auto` uses a model classifier to decide the appropriate permission level. Also corrected tab indentation in the constant block.

### Fixed

- **`ForkSessionViaStore` build error**: `ForkSessionViaStore` previously called an undefined helper `buildForkLines`, causing a compilation failure. The function has been rewritten with an inline implementation that loads entries from the store, filters sidechain entries, applies the optional `UpToMessageID` slice, remaps UUIDs, and writes the forked transcript to a new session key.
- **`SimpleMirrorBatcher` retry backoff**: Added 200 ms / 800 ms delays between retry attempts so transient store failures have time to resolve before the next attempt, matching Python SDK v0.1.65 behaviour (#857).

### Test Coverage

- **types_test.go**: +12 tests for new block types, constants, and structs.
- **parser_test.go**: +4 tests for `mirror_error`, `ServerToolUseBlock`, and `ServerToolResultBlock` parsing.
- **options_test.go**: +5 tests for `Skills` (all / list / nil), `SessionStore`, and `ThinkingConfig.Display`.
- **sessions_test.go**: +7 tests for `ListSubagents` and `GetSubagentMessages`.
- **session_mutations_test.go**: +1 test for cascading subagent directory deletion.
- **session_store_test.go** (new): 13 tests covering `InMemorySessionStore` conformance, `ProjectKeyForDirectory`, and `FilePathToSessionKey`.
- **session_summary_test.go** (new): 6 tests covering `FoldSessionSummary` semantics.
- **session_import_test.go** (new): 4 tests covering `ImportSessionToStore`.
- **types_base_store_test.go** (new): 3 tests for `BaseSessionStore` embedding and `ErrNotImplemented` sentinel.
- **session_store_validation_test.go** (new): 7 tests for `validateSessionStoreOptions` — nil options, no store, store without `ListSessions`, `ContinueConversation` requiring `ListSessions`, continue+resume skipping the check, full store, and `EnableFileCheckpointing` forbidden.
- **session_resume_test.go** (new): 12 tests for `applyMaterializedOptions` (3), `materializeResumeSession` (6), `isSafeSubpath`, and `writeJSONL`.
- **session_mutations_store_test.go** (new): 14 tests for `RenameSessionViaStore` (3), `TagSessionViaStore` (3), `DeleteSessionViaStore` (3), and `ForkSessionViaStore` (5).
- **sessions_store_test.go** (new): 24 tests for `ListSessionsFromStore` (6), `GetSessionInfoFromStore` (4), `GetSessionMessagesFromStore` (5), `ListSubagentsFromStore` (5), and `GetSubagentMessagesFromStore` (4).
- **internal/query_test.go**: +4 tests — `TestInitializeSendsSkillsListWhenSlice`, `TestInitializeOmitsSkillsForNil`, `TestInitializeOmitsSkillsForAll`, `TestTranscriptMirrorFramePeeled`.
- **internal/transport/subprocess_test.go**: +8 tests — thinking display forwarding, skills injection, `--session-mirror` flag.

## [0.1.57] - 2026-04-13

### Added

- **`PermissionModeAuto`**: Added `PermissionModeAuto = "auto"` constant to `PermissionMode` — ported from Python SDK v0.1.56 (#785). CLI v2.1.90+ and TypeScript SDK v0.2.91 both support `"auto"` mode; this is purely a type annotation addition.
- **`SystemPromptPreset.ExcludeDynamicSections`**: Added optional `ExcludeDynamicSections *bool` field to `SystemPromptPreset` — ported from Python SDK v0.1.57 (#797). When set, passes `excludeDynamicSections` in the `initialize` control message so the CLI strips per-user dynamic sections (working directory, auto-memory, git status) from the preset system prompt and re-injects them into the first user message, keeping the system prompt byte-identical across users for cross-user prompt-cache hits. Older CLIs silently ignore the field.
- **MCP large output test file**: Added `internal/transport/mcp_large_output_test.go` documenting the two-layer CLI spill mechanism and confirming SDK env-var handling — ported from Python SDK `test_mcp_large_output.py`. Tests cover `MAX_MCP_OUTPUT_TOKENS` passthrough, `CLAUDECODE` stripping, `CLAUDE_AGENT_SDK_VERSION` invariants, and layer-2 threshold boundary documentation (#756)

### Changed

- **`AgentDefinition.Effort` supports integer values**: Changed `Effort` field type from `string` to `interface{}` so it now accepts both string literals (`"low"`, `"medium"`, `"high"`, `"max"`) and numeric integer effort budgets — aligned with Python SDK where `effort: Literal[...] | int | None` (#782)
- **Thinking flags**: Fixed thinking config CLI flag generation — ported from Python SDK v0.1.57 (#796):
  - `adaptive` → `--thinking adaptive` (was `--thinking-mode adaptive`)
  - `enabled` → `--max-thinking-tokens <budget_tokens>` (was `--thinking-mode enabled` + `--thinking-budget-tokens`)
  - `disabled` → `--thinking disabled` (was `--thinking-mode disabled`)
  - Deprecated `max_thinking_tokens` only emitted when `thinking` is unset

### Test Coverage

- **types_test.go**: `TestPermissionModeAllConstants` updated to include `PermissionModeAuto`
- **options_test.go**: +2 tests — `TestOptionsWithPermissionMode` (auto case), `TestOptionsWithSystemPromptPresetAndExcludeDynamicSections`
- **internal/query_test.go**: +2 tests — `TestQueryInitializeSendsExcludeDynamicSections`, `TestQueryInitializeOmitsExcludeDynamicSectionsWhenUnset`
- **internal/transport/subprocess_extended_test.go**: Updated "thinking config" test case and added `TestBuildCommand_ThinkingPrecedence`; new parametrized tests for adaptive/enabled/disabled thinking types with absence assertions
- **types_test.go**: +2 tests — `TestAgentDefinition_EffortAsInt`, `TestVersion`
- **internal/transport/subprocess_test.go**: +3 tests — `TestSDKVersionAlwaysSet`, `TestSDKVersionNotOverridableByUserEnv`, `TestMAXMCPOutputTokensPassthrough`
- **internal/transport/mcp_large_output_test.go**: +11 tests — `TestLayer1*` (3), `TestEnvInheritedFromOSEnviron`, `TestOptionsEnvOverridesOSEnviron`, `TestCLAUDECODEStrippedInMCPTest`, `TestSDKManagedVarsAlwaysSet`, `TestSDKVersionCannotBeOverriddenByUserEnvInMCPTest`, `TestLayer2*` (3)
- Total: 351 tests passing across all packages

## [0.1.56] - 2026-04-13

### Added

- **SDK version constant**: Added top-level `Version = "0.1.57"` constant and `internal/transport/version.go` (`sdkVersion`) so callers and the subprocess layer can reference the current SDK version without circular imports
- **`CLAUDE_AGENT_SDK_VERSION` env var**: The subprocess now always sets `CLAUDE_AGENT_SDK_VERSION` in the CLI subprocess environment after user-provided env, matching Python SDK behavior. User env cannot override this value

## [0.1.55] - 2025-04-06

### Added

- **AgentDefinition fields**: Added `Background` (`*bool`), `Effort` (`string`: "low"/"medium"/"high"/"max"), and `PermissionMode` (`PermissionMode`) fields to `AgentDefinition` — ported from Python SDK v0.1.54 (#782)
- **MCP MaxResultSizeChars**: Added `MaxResultSizeChars` field to `ToolAnnotations`. When set, the SDK forwards it as `_meta["anthropic/maxResultSizeChars"]` in `tools/list` responses to bypass Zod annotation stripping in the CLI — ported from Python SDK v0.1.55 (#756)

### Bug Fixes

- **Deadlock in standalone Query/QuerySync**: Fixed a deadlock where the `Query()` goroutine would hang indefinitely after receiving a `ResultMessage`. The circular dependency was: goroutine exit → `q.Close()` → stdin EOF → CLI exits → stdout EOF → channels close → goroutine exit. The fix calls `q.EndInput()` after forwarding a `ResultMessage`, breaking the cycle by closing stdin immediately so the CLI can exit gracefully — equivalent to Python SDK v0.1.53 (#780)
- **Setting sources empty string**: Fixed `--setting-sources` being passed as an empty string when not configured, which caused the CLI to misparse subsequent flags. The flag is now omitted entirely when `SettingSources` is nil or empty — ported from Python SDK v0.1.53 (#778)

### Test Coverage

- **query_test.go**: +2 tests — `TestQueryDeadlockRegression`, `TestQuerySyncDeadlockRegression`
- **types_test.go**: +7 tests — `TestAgentDefinition_BackgroundField`, `TestAgentDefinition_BackgroundOmittedWhenNil`, `TestAgentDefinition_EffortField`, `TestAgentDefinition_EffortOmittedWhenEmpty`, `TestAgentDefinition_PermissionModeField`, `TestAgentDefinition_AllNewFieldsCombined`
- **internal/transport/subprocess_test.go**: +3 tests — `TestSettingSourcesOmittedWhenNil`, `TestSettingSourcesOmittedWhenEmpty`, `TestSettingSourcesPassedWhenPopulated`
- **internal/sdk_mcp_integration_test.go**: +1 test — `TestToolAnnotations_MaxResultSizeChars`
- Total: 438 tests passing across all packages

## [0.1.52] - 2025-03-30

### Added

- **Context usage fields**: Added 8 new fields to `ContextUsageResponse`: `AutoCompactThreshold`, `DeferredBuiltinTools`, `SystemTools`, `SystemPromptSections`, `SlashCommands`, `Skills`, `MessageBreakdown`, `APIUsage` — aligned with Python SDK v0.1.52 (#764)
- **Typed GetContextUsage return**: Changed `ClaudeSDKClient.GetContextUsage()` return type from `map[string]interface{}` to `*ContextUsageResponse` for type-safe access to context usage data — aligned with Python SDK v0.1.52 (#764)
- **SdkBeta type**: Added `SdkBeta` type alias and `SdkBetaContext1M` constant for typed beta feature flags. Changed `Betas` field in `ClaudeAgentOptions` from `[]string` to `[]SdkBeta` (backward-compatible type alias)
- **Session mutations**: Added `ForkSession()`, `DeleteSession()`, `TagSession()`, `RenameSession()` functions with full Unicode sanitization support — ported from Python SDK v0.1.49–v0.1.51 (#668, #670, #744)
- **AgentDefinition fields**: Added `Skills`, `Memory`, `McpServers` (v0.1.49), `DisallowedTools`, `MaxTurns`, `InitialPrompt` (v0.1.51) fields with camelCase JSON tags (#684, #759)
- **SDKSessionInfo fields**: Added `Tag`, `CreatedAt`, and `FirstPrompt` fields to `SDKSessionInfo` — ported from Python SDK v0.1.50 (#667)
- **RateLimitEvent**: Added typed `RateLimitEvent` message with all rate-limit fields — ported from Python SDK v0.1.49 (#648)
- **AssistantMessage usage**: Preserved per-turn `Usage` on `AssistantMessage` for token tracking — ported from Python SDK v0.1.49 (#685)
- **ResultMessage fields**: Added `Errors` field and preserved dropped fields for forward compatibility — ported from Python SDK v0.1.51 (#718, #749)
- **SystemPromptFile**: Added `SystemPromptFile` option to `ClaudeAgentOptions` for `--system-prompt-file` CLI flag — ported from Python SDK v0.1.51 (#591)
- **Effort option**: Added `Effort` field to `ClaudeAgentOptions` for controlling thinking depth — ported from Python SDK v0.1.48

### Bug Fixes

- **Fine-grained tool streaming**: Fixed `IncludePartialMessages=true` not delivering `input_json_delta` events by enabling the `CLAUDE_CODE_ENABLE_FINE_GRAINED_TOOL_STREAMING` environment variable in the subprocess
- **Forward-compatible message parsing**: Unknown message types are silently skipped instead of causing errors
- **Context cancellation in control handlers**: `handleCanUseTool` and `handleHookCallback` now properly check context cancellation before executing callbacks, ensuring `control_cancel_request` messages from the CLI actually interrupt in-flight operations — ported from Python SDK v0.1.52 (#751)

### Test Coverage

- **types_test.go**: +16 tests — PermissionMode constants, McpServerStatus (connected/minimal/failed/proxy/wrapper/round-trip), AgentDefinition JSON serialization with camelCase verification, ContextUsageResponse new fields, SdkBeta constants
- **sessions_test.go**: +35 tests — `extractFirstPromptFromHead`, `ListSessions` (15 scenarios), `GetSessionMessages` (14 scenarios), `BuildConversationChain`
- **session_mutations_test.go**: +25 tests — `appendToSession`, `RenameSession`, `TagSession`, `SanitizeUnicode`, `DeleteSession`, `ForkSession` (10 scenarios)
- **client_streaming_test.go**: +9 tests — MCP reconnect/toggle/stop/status control requests, typed `GetContextUsage` response validation
- **internal/query_test.go**: +6 tests — `TestCancelRequestCancelsInflightHook`, `TestCancelRequestForUnknownIDIsNoop`, `TestCompletedRequestRemovedFromInflight`, `TestCancelRequestPreventsResponse`, `TestHandleCanUseToolWithCancelledContext`, `TestHandleHookCallbackWithCancelledContext`
- Total: 426 tests passing across all packages

## [0.1.46] - 2025-03-05

### Added

- **Task message types**: Added `TaskStartedMessage`, `TaskProgressMessage`, `TaskNotificationMessage` types for handling task lifecycle events. Includes `TaskUsage` struct and `TaskNotificationStatus` constants.
- **MCP status types**: Added `McpServerConnectionStatus`, `McpToolAnnotations`, `McpToolInfo`, `McpServerInfo`, `McpSdkServerConfigStatus`, `McpClaudeAIProxyServerConfig`, `McpServerStatus`, and `McpStatusResponse` types.
- **MCP control methods**: Added `ReconnectMCPServer()`, `ToggleMCPServer()`, and `StopTask()` methods to `ClaudeSDKClient`.
- **Session management**: Added `ListSessions()` and `GetSessionMessages()` functions for reading session history. Includes `SDKSessionInfo` and `SessionMessage` types.
- **Hook subagent context**: Added `agent_id` and `agent_type` fields to `HookInput` for tool-lifecycle hooks (PreToolUse, PostToolUse, PostToolUseFailure, PermissionRequest).

### Changed

- **GetMCPStatus return type**: Changed from `map[string]interface{}` to typed `*McpStatusResponse`.
- **ResultMessage**: Added `StopReason` field.

## [0.1.40] - 2025-02-24

### Bug Fixes

- **Unknown message type handling**: Fixed an issue where unrecognized CLI message types (e.g., `rate_limit_event`) would crash the session by returning errors from `ParseMessage`. Unknown message types are now silently skipped (returning `(nil, nil)`), making the SDK forward-compatible with future CLI message types. This aligns with the Python SDK behavior in version 0.1.40.

### Added

- **Forward compatibility tests**: Added comprehensive tests in `parser_rate_limit_test.go` to verify that unknown message types (including `rate_limit_event`) are properly handled without crashing the SDK.
- **Updated test expectations**: Modified `TestParseInvalidMessage` and `TestMessageParseErrorContainsData` to align with the new forward-compatible behavior.

### Changed

- `ParseMessage()` now returns `(nil, nil)` for unknown message types instead of returning an error
- All callers of `ParseMessage()` in `client.go` and `query.go` now properly handle `nil` message returns

## [0.1.36] - 2024-12-19

### Added

- Initial release of the Go SDK
- Feature parity with Python SDK 0.1.36
- Support for bidirectional streaming communication with Claude Code CLI
- MCP (Model Context Protocol) server support
- Custom tools and hooks support
- Structured outputs support
- Session management and forking
- Permission management
- File checkpointing and rewind functionality
