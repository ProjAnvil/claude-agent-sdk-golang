package transport

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
)

const (
	// DefaultMaxBufferSize is the default maximum buffer size (1MB).
	DefaultMaxBufferSize = 1024 * 1024
	// MinimumCLIVersion is the minimum supported Claude Code version.
	MinimumCLIVersion = "2.0.0"
	// VerbatimPromptsMinimumCLIVersion is the first Claude Code version that
	// honors `client_composed` on user messages, which
	// TransportOptions.VerbatimPrompts relies on.
	VerbatimPromptsMinimumCLIVersion = "2.1.248"
	// sdkReadsSessionStateEnv asks the CLI for `session_state_changed`
	// frames marked `sdk_host_only`, which the SDK reads to tell when a run
	// is over and keeps out of the caller's stream. CLIs that predate it
	// send no frames. Mirrors Python's _SDK_READS_SESSION_STATE_ENV.
	sdkReadsSessionStateEnv = "CLAUDE_CODE_SDK_READS_SESSION_STATE"
	// skipVersionCheckEnv mirrors Python's CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK
	// (subprocess_cli.py): set to any non-empty value, it disables the
	// init-frame CLI version check entirely.
	skipVersionCheckEnv = "CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK"
	// explicitClientAppEnv carries the app label supplied by the caller.
	explicitClientAppEnv = "CLAUDE_AGENT_SDK_CLIENT_APP"
	// derivedClientAppEnv carries a label derived by an outer SDK session.
	// The Go SDK never derives one and strips any inherited value, so an
	// outer session's app name is not reused here. Python keeps its
	// derivation disabled until Claude Code 999.0.0; no released CLI
	// qualifies, and current CLIs do not read this variable.
	derivedClientAppEnv = "CLAUDE_AGENT_SDK_DERIVED_CLIENT_APP"
	// W3C trace context keys passed to the CLI subprocess.
	traceParentEnv = "TRACEPARENT"
	traceStateEnv  = "TRACESTATE"
)

// cmdExeMetacharacters are the cmd.exe metacharacters (plus the quote
// character cmd.exe uses to toggle its quoting state, and "!", which expands
// like "%" when delayed expansion is enabled). See rejectWindowsBatchCLI /
// rejectWindowsCmdMetacharacters.
const cmdExeMetacharacters = `&|<>^%!"`

// skillNameInvalidChars matches characters that can never ride safely in a
// Skill(name) rule: parentheses and commas are delimiters to the
// --allowedTools tokenizer, and control characters (C0, DEL, C1) never appear
// in a skill directory name. U+FEFF is here rather than with the whitespace
// check because the CLI trims it as whitespace and unicode.IsSpace does not.
var skillNameInvalidChars = regexp.MustCompile(`[(),\x00-\x1f\x7f-\x9f\x{feff}]`)

// cliVersionPattern matches an x.y.z version at the very start of the
// version the CLI reports in its init frame (e.g. "2.1.248 (Claude Code)").
// Python anchors the same pattern with re.match, so a version appearing
// anywhere other than the beginning is not the CLI's version.
var cliVersionPattern = regexp.MustCompile(`^\d{1,9}\.\d{1,9}\.\d{1,9}`)

// StampUserMessage applies TransportOptions.VerbatimPrompts to an outgoing
// user message: it returns msg unchanged when verbatim is off, and otherwise
// a shallow copy with client_composed set to true (overwriting any
// caller-supplied value) so the CLI delivers the text exactly as written —
// no @path file-mention expansion and no slash-command dispatch. The
// caller's map is never mutated. Mirrors the Python SDK's stamp_user_message
// (_internal/query.py); it lives in the transport package because
// streamInput needs it and internal cannot be imported here.
func StampUserMessage(msg map[string]interface{}, verbatim bool) map[string]interface{} {
	if !verbatim {
		return msg
	}
	stamped := make(map[string]interface{}, len(msg)+1)
	for k, v := range msg {
		stamped[k] = v
	}
	stamped["client_composed"] = true
	return stamped
}

// checkCLIVersion warns when the CLI's first init frame shows it is too old
// to report a version, or when VerbatimPrompts is on and the CLI predates
// client_composed. The version comes from the running CLI's init frame, not
// from a separate `cli_path -v` process: cli_path is executed only by
// Connect. Mirrors Python's _check_claude_version (subprocess_cli.py,
// v0.2.181). The check runs once, is gated on
// CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK, and can never fail Connect.
func (t *SubprocessTransport) checkCLIVersion(data map[string]interface{}) {
	if t.versionChecked || os.Getenv(skipVersionCheckEnv) != "" {
		return
	}
	if data["type"] != "system" || data["subtype"] != "init" {
		return
	}
	t.versionChecked = true

	version, _ := data["claude_code_version"].(string)
	match := cliVersionPattern.FindString(strings.TrimSpace(version))
	if match == "" {
		slog.Warn(fmt.Sprintf(
			"Claude Code at %s is too old to report its version, and may be "+
				"unsupported in the Agent SDK. Minimum required version is %s. "+
				"Some features may not work correctly.",
			t.cliPath, MinimumCLIVersion))
	}
	minimum := VerbatimPromptsMinimumCLIVersion
	if t.options != nil && t.options.VerbatimPrompts &&
		(match == "" || compareCLIVersions(match, minimum) < 0) {
		slog.Warn(fmt.Sprintf(
			"verbatim_prompts is enabled, but Claude Code "+
				"version %s at %s ignores it: prompts will still "+
				"have @path mentions expanded and slash commands dispatched. "+
				"Claude Code %s or later is required.",
			versionOrUnknown(version), t.cliPath, minimum))
	}
}

// versionOrUnknown keeps an absent CLI version out of the warning text.
func versionOrUnknown(version string) string {
	if version == "" {
		return "unknown"
	}
	return version
}

// compareCLIVersions compares two dot-separated numeric version strings
// component-wise, returning -1 when a < b, 0 when equal, and 1 when a > b.
// Missing or non-numeric components count as 0; callers pass either a
// regex-extracted x.y.z or one of the fixed minimum-version constants, so
// both sides are always three numeric components in practice.
func compareCLIVersions(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(as) {
			av, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			bv, _ = strconv.Atoi(bs[i])
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return 0
}

// SubprocessTransport implements Transport using Claude Code CLI subprocess.
type SubprocessTransport struct {
	prompt        interface{} // string or chan map[string]interface{}
	options       *TransportOptions
	cliPath       string
	cwd           string
	process       *exec.Cmd
	stdin         io.WriteCloser
	stdout        io.ReadCloser
	stderr        io.ReadCloser
	ready         bool
	maxBufferSize int
	writeMu       sync.Mutex
	exitError     error
	messages      chan map[string]interface{}
	errors        chan error
	closed        bool
	closeMu       sync.Mutex
	// closedCh is closed by Close (exactly once; the closed flag under
	// closeMu gates it) so a readStdout parked on a full messages channel is
	// released instead of leaking. Assigned in NewSubprocessTransport before
	// any goroutine starts; only closed thereafter, so receiving needs no
	// lock. Test doubles that construct the struct directly leave it nil —
	// a nil channel is simply never ready, which degrades the select to
	// today's blocking send.
	closedCh chan struct{}
	// waitMu serializes process reaping: os/exec.Cmd.Wait is not safe for
	// concurrent use, and both readStdout's teardown and Close's graceful
	// shutdown need the process's exit status. The first caller runs Wait;
	// later callers block until it finishes and observe the stored result.
	waitMu     sync.Mutex
	waitCalled bool
	waitErr    error
	// goos overrides runtime.GOOS for the Windows-only validation in
	// Connect; empty means runtime.GOOS. Test seam only.
	goos string
	// versionChecked gates the init-frame version check. It is set at
	// construction when CLAUDE_AGENT_SDK_SKIP_VERSION_CHECK is non-empty, so
	// the check never runs in that case.
	versionChecked bool
}

// NewSubprocessTransport creates a new subprocess transport.
func NewSubprocessTransport(prompt interface{}, opts *TransportOptions) (*SubprocessTransport, error) {
	if opts == nil {
		opts = DefaultTransportOptions()
	}

	cliPath := opts.CLIPath
	if cliPath == "" {
		var err error
		cliPath, err = findCLI()
		if err != nil {
			return nil, err
		}
	}

	maxBufferSize := opts.MaxBufferSize
	if maxBufferSize <= 0 {
		maxBufferSize = DefaultMaxBufferSize
	}

	return &SubprocessTransport{
		prompt:         prompt,
		options:        opts,
		cliPath:        cliPath,
		cwd:            opts.CWD,
		maxBufferSize:  maxBufferSize,
		messages:       make(chan map[string]interface{}, 100),
		errors:         make(chan error, 10),
		closedCh:       make(chan struct{}),
		versionChecked: os.Getenv(skipVersionCheckEnv) != "",
	}, nil
}

// CLINotFoundError indicates that the Claude Code CLI is not installed.
type CLINotFoundError struct {
	CLIPath string
	// windows selects the Windows remediation message (the native
	// installer); npm is not recommended there because it installs a
	// claude.cmd shim, which Connect refuses to run.
	windows bool
}

func (e *CLINotFoundError) Error() string {
	var msg string
	if e.windows {
		msg = "Claude Code not found. Install the native claude.exe with (PowerShell):\n" +
			"  irm https://claude.ai/install.ps1 | iex\n\n" +
			"Or provide the path to a claude.exe via options:\n" +
			"  &TransportOptions{CLIPath: \"C:\\\\path\\\\to\\\\claude.exe\"}\n\n" +
			"(npm install -g @anthropic-ai/claude-code produces a claude.cmd shim, " +
			"which this SDK refuses to run on Windows.)"
	} else {
		msg = "Claude Code not found. Install with:\n" +
			"  curl -fsSL https://claude.ai/install.sh | bash\n\n" +
			"If already installed, provide the path via options:\n" +
			"  &TransportOptions{CLIPath: \"/path/to/claude\"}"
	}
	if e.CLIPath != "" {
		msg = fmt.Sprintf("%s: %s", msg, e.CLIPath)
	}
	return msg
}

// CLIConnectionError indicates connection issues.
type CLIConnectionError struct {
	Message string
	Cause   error
}

func (e *CLIConnectionError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *CLIConnectionError) Unwrap() error {
	return e.Cause
}

// ProcessError indicates CLI process failure.
type ProcessError struct {
	Message  string
	ExitCode int
	Stderr   string
}

func (e *ProcessError) Error() string {
	msg := e.Message
	if e.ExitCode != 0 {
		msg = fmt.Sprintf("%s (exit code: %d)", msg, e.ExitCode)
	}
	if e.Stderr != "" {
		msg = fmt.Sprintf("%s\nError output: %s", msg, e.Stderr)
	}
	return msg
}

// JSONDecodeError indicates JSON parsing failure.
type JSONDecodeError struct {
	Line  string
	Cause error
}

func (e *JSONDecodeError) Error() string {
	truncated := e.Line
	if len(truncated) > 100 {
		truncated = truncated[:100] + "..."
	}
	return fmt.Sprintf("failed to decode JSON: %s", truncated)
}

func (e *JSONDecodeError) Unwrap() error {
	return e.Cause
}

// BufferOverflowError indicates buffer size exceeded.
type BufferOverflowError struct {
	BufferSize int
	Limit      int
}

func (e *BufferOverflowError) Error() string {
	return fmt.Sprintf("JSON message exceeded maximum buffer size of %d bytes (current: %d)", e.Limit, e.BufferSize)
}

// findCLI searches for the Claude Code CLI binary.
func findCLI() (string, error) {
	return findCLIForGOOS(runtime.GOOS)
}

// findCLIForGOOS is findCLI with the target OS as a parameter, so the
// Windows-only branches are testable on POSIX hosts.
func findCLIForGOOS(goos string) (string, error) {
	// Check bundled CLI first
	if bundled := findBundledCLI(); bundled != "" {
		return bundled, nil
	}

	// Windows: only a native claude.exe from absolute PATH entries.
	// CreateProcess cannot run an extensionless wrapper script, Connect
	// refuses npm's claude.cmd shim, and exec.LookPath would search the
	// working directory first. Relative PATH entries are skipped for the
	// same reason (Python SDK #1484).
	if goos == "windows" {
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if !filepath.IsAbs(dir) {
				continue
			}
			candidate := filepath.Join(dir, "claude.exe")
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, nil
			}
		}
	} else if cli, err := exec.LookPath("claude"); err == nil {
		return cli, nil
	}

	// Check common locations
	home, _ := os.UserHomeDir()
	for _, path := range cliSearchLocations(home, goos) {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}

	return "", &CLINotFoundError{windows: goos == "windows"}
}

// cliSearchLocations lists the fixed fallback install locations probed after
// PATH. On Windows only the native installer's claude.exe is probed: an
// extensionless match (a WSL / git-bash script artifact at
// ~/.local/bin/claude) would preempt the explanatory batch-script refusal
// with an opaque spawn failure, and a rooted-but-driveless
// "/usr/local/bin/claude" resolves against the current drive
// (C:\usr\local\bin\...), a location another local user can create -- a
// binary-planting probe.
func cliSearchLocations(home, goos string) []string {
	if goos == "windows" {
		return []string{filepath.Join(home, ".local/bin/claude.exe")}
	}
	return []string{
		filepath.Join(home, ".npm-global/bin/claude"),
		"/usr/local/bin/claude",
		filepath.Join(home, ".local/bin/claude"),
		filepath.Join(home, "node_modules/.bin/claude"),
		filepath.Join(home, ".yarn/bin/claude"),
		filepath.Join(home, ".claude/local/claude"),
	}
}

// isWindowsNativeExe reports whether cliPath's final component names an image
// CreateProcess runs directly (.exe / .com), used only to decide which
// discovery result to prefer. It is not a security gate: every returned path
// still passes rejectWindowsBatchCLI in Connect.
func isWindowsNativeExe(cliPath string) bool {
	name := strings.ReplaceAll(cliPath, "\\", "/")
	name = name[strings.LastIndex(name, "/")+1:]
	name = strings.ToLower(strings.TrimRight(name, ". "))
	return strings.HasSuffix(name, ".exe") || strings.HasSuffix(name, ".com")
}

// isWindowsBatchCLI reports whether cliPath names a .bat/.cmd batch script on
// Windows. Always false off Windows. See rejectWindowsBatchCLI for why
// spawning such a script is refused.
func isWindowsBatchCLI(cliPath string) bool {
	return isWindowsBatchCLIForGOOS(cliPath, runtime.GOOS)
}

// isWindowsBatchCLIForGOOS is isWindowsBatchCLI with the target OS as a
// parameter, so the Windows branch is testable on POSIX CI hosts.
//
// Deliberately plain string logic rather than filepath: filepath parses
// several of the cases below differently per OS, and the tests run on POSIX
// CI while the code runs on Windows.
//
// EVERY path component is classified, not only the final one. Win32 opens a
// path after lexical normalization -- "." / ".." collapsing, repeated
// separators, and position-dependent trailing dot/space trimming (a middle
// ".. " or "..." stays a literal name while a final one trims to ".." or
// vanishes) -- and any attempt to re-derive the effective final component
// here is a race against that ruleset: get one rule slightly wrong and a
// spelling such as "claude.cmd\...\.." resolves to claude.cmd on Windows
// while the simulation lands on some other name. Refusing whenever ANY
// component carries a batch extension closes that whole class outright,
// because every normalization trick still has to spell the .bat/.cmd
// component somewhere in the string. It costs nothing legitimate: no real
// claude.exe lives beneath a directory named like a batch file.
//
// Within a component, Win32 finds the extension with a last-dot scan over
// the WHOLE component, stream spec included -- "claude:evil.cmd" has
// extension ".cmd" -- while an NTFS stream spec also opens its base file --
// "claude.cmd:stream" opens claude.cmd -- and a drive prefix
// ("C:claude.cmd") rides in the same component. Splitting each component on
// ":" covers all of these: colons cannot appear in real file names, so no
// legitimate segment is over-refused. Trailing dots and spaces, which
// Windows strips at path resolution, are stripped per segment (the same
// normalization Rust's CVE-2024-24576 fix applies), and a bare ".cmd"
// counts as a batch extension (as Win32 PathFindExtension treats it).
func isWindowsBatchCLIForGOOS(cliPath, goos string) bool {
	if goos != "windows" {
		return false
	}
	for _, component := range strings.Split(strings.ReplaceAll(cliPath, "\\", "/"), "/") {
		for _, segment := range strings.Split(component, ":") {
			segment = strings.ToLower(strings.TrimRight(segment, ". "))
			if strings.HasSuffix(segment, ".bat") || strings.HasSuffix(segment, ".cmd") {
				return true
			}
		}
	}
	return false
}

// rejectWindowsBatchCLI refuses to execute a .bat/.cmd script as the CLI on
// Windows.
//
// Windows has no shebang mechanism: CreateProcess runs batch scripts by
// silently rewriting the spawn into a "cmd.exe /c" invocation, and cmd.exe
// re-parses the whole command line at execution time. Go's os/exec quotes
// arguments for the MSVCRT argv rules only, not for cmd.exe, so cmd.exe
// metacharacters inside an argument value -- for example a session title
// passed to --resume -- reach cmd.exe unescaped and can execute injected
// commands. Reliable escaping for cmd.exe does not exist (%VAR% expands even
// inside double quotes), so spawning a batch script with runtime-provided
// arguments cannot be made safe. Refusing is the same remediation Node.js
// shipped for this vulnerability class (CVE-2024-27980, "BatBadBut").
//
// In practice this refuses npm's claude.cmd shim, which findCLI returns only
// when no native claude.exe is discoverable. The alternatives in the error
// message avoid cmd.exe entirely.
func rejectWindowsBatchCLI(cliPath string) error {
	return rejectWindowsBatchCLIForGOOS(cliPath, runtime.GOOS)
}

func rejectWindowsBatchCLIForGOOS(cliPath, goos string) error {
	if !isWindowsBatchCLIForGOOS(cliPath, goos) {
		return nil
	}
	return &CLIConnectionError{Message: fmt.Sprintf(
		"Refusing to execute batch script %q: Windows runs "+
			".bat/.cmd files via cmd.exe, which can execute commands "+
			"injected through CLI arguments, and no reliable escaping for "+
			"cmd.exe exists. Use a native claude executable instead: "+
			"install Claude Code natively "+
			"(irm https://claude.ai/install.ps1 | iex), or point "+
			"TransportOptions.CLIPath at a claude.exe.", cliPath)}
}

// rejectWindowsCmdMetacharacters is defense in depth for Windows: it rejects
// cmd.exe metacharacters in option values.
//
// With batch-script spawning refused (rejectWindowsBatchCLI), these
// characters are harmless: os/exec quotes correctly for native executables.
// They are rejected anyway so that Resume / SessionID / ResumeSessionAt /
// ResumeDropsTurn values, which applications commonly take from external
// input, stay inert even if a cmd.exe hop is ever reintroduced between the
// SDK and the CLI. No format is imposed beyond this (resume values may be
// arbitrary session titles, not only UUIDs), and POSIX behavior is unchanged.
func rejectWindowsCmdMetacharacters(optionName, value string) error {
	return rejectWindowsCmdMetacharactersForGOOS(optionName, value, runtime.GOOS)
}

func rejectWindowsCmdMetacharactersForGOOS(optionName, value, goos string) error {
	if goos != "windows" {
		return nil
	}
	var bad []rune
	seen := make(map[rune]bool)
	for _, c := range value {
		if (strings.ContainsRune(cmdExeMetacharacters, c) || c == '\r' || c == '\n') && !seen[c] {
			seen[c] = true
			bad = append(bad, c)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Slice(bad, func(i, j int) bool { return bad[i] < bad[j] })
	quoted := make([]string, len(bad))
	for i, c := range bad {
		quoted[i] = "'" + string(c) + "'"
	}
	return fmt.Errorf("%s value %q contains characters that are unsafe to pass "+
		"on a Windows command line: [%s]", optionName, value, strings.Join(quoted, ", "))
}

// validateSkillsOptions rejects Skills values other than nil, "all", or a
// []string of valid skill names.
//
// A bare string other than "all" is almost always a caller bug (in the
// Python SDK it would silently iterate as characters), and any other type
// would be silently ignored when the argv is built, installing no skill
// filter at all. Failing closed mirrors the Python SDK (#1145).
func validateSkillsOptions(skills interface{}) error {
	switch s := skills.(type) {
	case nil:
		return nil
	case string:
		if s == "all" {
			return nil
		}
		return fmt.Errorf("ClaudeAgentOptions.skills must be a list of skill names or "+
			"\"all\", got '%s'. Did you mean ['%s']?", s, s)
	case []string:
		for _, name := range s {
			if err := validateSkillName(name); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("ClaudeAgentOptions.skills must be a list of skill names or "+
			"\"all\", got %v.", skills)
	}
}

// validateSkillName rejects skill names that cannot ride safely in a
// Skill(name) rule.
//
// Names from Options.Skills are formatted into the --allowedTools value,
// which the CLI splits into rules on commas and spaces outside parentheses.
// That tokenizer does not honor escape sequences -- escaping exists only in
// the per-rule grammar, applied after splitting -- so a name carrying a
// delimiter cannot be passed through reliably: what it tokenizes into
// depends on what surrounds it.
//
// Names that tokenize cleanly but can never match the listed skill are
// rejected too, so a dead rule fails loudly here instead of silently
// granting nothing. Each check below states its own reason.
func validateSkillName(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("skill names must be non-empty strings")
	}
	// Go strings are UTF-8 bytes, so the Python surrogate check has no
	// direct equivalent; reject invalid UTF-8 instead -- no CLI-discovered
	// skill name contains it.
	if !utf8.ValidString(name) {
		return fmt.Errorf("invalid skill name %q: contains invalid UTF-8,"+
			" which can never match a skill the CLI discovered.", name)
	}
	if name != strings.TrimSpace(name) {
		return fmt.Errorf("invalid skill name %q: leading or trailing whitespace"+
			" can never match — the Skill tool trims the invoked name.", name)
	}
	if skillNameInvalidChars.MatchString(name) {
		return fmt.Errorf("invalid skill name %q: parentheses, commas, control"+
			" characters, and byte-order marks are not allowed. Names match"+
			" the skill's directory name, or 'plugin:skill' for"+
			" plugin-qualified skills.", name)
	}
	if name == "*" {
		return fmt.Errorf("invalid skill name '*': use skills=\"all\" to enable every skill.")
	}
	if strings.HasSuffix(name, ":*") || strings.HasSuffix(name, " *") {
		return fmt.Errorf("invalid skill name %q: wildcard-suffix names are not"+
			" allowed; list each skill by its exact name.", name)
	}
	if strings.HasPrefix(name, "/") {
		return fmt.Errorf("invalid skill name %q: skill names may not start with"+
			" '/'. The skills option takes the canonical name, not the"+
			" slash-command form.", name)
	}
	if strings.Contains(name, "\\\\") {
		return fmt.Errorf("invalid skill name %q: consecutive backslashes are not"+
			" allowed — the per-rule parser collapses them, so the rule"+
			" would name a different skill.", name)
	}
	if strings.HasSuffix(name, "\\") {
		return fmt.Errorf("invalid skill name %q: names may not end with an"+
			" unpaired backslash.", name)
	}
	return nil
}

// findBundledCLI looks for a bundled CLI binary.
func findBundledCLI() string {
	execPath, err := os.Executable()
	if err != nil {
		return ""
	}

	cliName := "claude"
	if runtime.GOOS == "windows" {
		cliName = "claude.exe"
	}

	bundledPath := filepath.Join(filepath.Dir(execPath), "_bundled", cliName)
	if info, err := os.Stat(bundledPath); err == nil && !info.IsDir() {
		return bundledPath
	}

	return ""
}

// Connect starts the CLI subprocess.
func (t *SubprocessTransport) Connect(ctx context.Context) error {
	if t.process != nil {
		return nil
	}

	goos := t.goos
	if goos == "" {
		goos = runtime.GOOS
	}

	// Validate the resolved CLI path and option values before anything is
	// spawned with them (#1127, #1145).
	if err := rejectWindowsBatchCLIForGOOS(t.cliPath, goos); err != nil {
		return err
	}
	if err := rejectWindowsCmdMetacharactersForGOOS("resume", t.options.Resume, goos); err != nil {
		return err
	}
	if err := rejectWindowsCmdMetacharactersForGOOS("session_id", t.options.SessionID, goos); err != nil {
		return err
	}
	if t.options.ResumeSessionAt != "" {
		if err := rejectWindowsCmdMetacharactersForGOOS("resume_session_at", t.options.ResumeSessionAt, goos); err != nil {
			return err
		}
	}
	if t.options.ResumeDropsTurn != nil {
		if err := rejectWindowsCmdMetacharactersForGOOS("resume_drops_turn", *t.options.ResumeDropsTurn, goos); err != nil {
			return err
		}
	}
	if err := validateSkillsOptions(t.options.Skills); err != nil {
		return err
	}

	cmd, err := t.buildCommandChecked(ctx)
	if err != nil {
		return err
	}
	t.process = cmd

	t.stdin, err = cmd.StdinPipe()
	if err != nil {
		return &CLIConnectionError{Message: "failed to create stdin pipe", Cause: err}
	}

	t.stdout, err = cmd.StdoutPipe()
	if err != nil {
		return &CLIConnectionError{Message: "failed to create stdout pipe", Cause: err}
	}

	t.stderr, err = cmd.StderrPipe()
	if err != nil {
		return &CLIConnectionError{Message: "failed to create stderr pipe", Cause: err}
	}

	if t.cwd != "" {
		cmd.Dir = t.cwd
	}

	if err := cmd.Start(); err != nil {
		if os.IsNotExist(err) {
			return &CLINotFoundError{CLIPath: t.cliPath}
		}
		return &CLIConnectionError{Message: "failed to start Claude Code", Cause: err}
	}

	t.ready = true

	// The CLI version check reads the first system/init frame from stdout.
	// Connect never runs a second `<cli_path> -v` process.
	go t.readStdout()
	go t.readStderr()

	// Handle input
	if ch, ok := t.prompt.(chan map[string]interface{}); ok {
		// For channel prompts, stream messages to stdin
		go t.streamInput(ch)
	}
	// For string prompts, stdin is kept open so caller can write messages
	// (matching Python SDK behavior where write happens after connect)

	return nil
}

// streamInput reads messages from the channel and writes them to stdin.
// Every user frame is stamped with client_composed when
// VerbatimPrompts is on (StampUserMessage), covering channel prompts for
// both Query() and ClaudeSDKClient.Connect, which hand their prompt channel
// to the transport. Stamping is idempotent, so a caller that also stamps
// (or a future stamping site upstream) cannot double-mark a message.
// NOTE: Does NOT close stdin when the channel is drained. Stdin must remain
// open so the SDK can write MCP control_response messages back to the CLI.
// Stdin will be closed when Transport.Close() is called.
func (t *SubprocessTransport) streamInput(ch chan map[string]interface{}) {

	for msg := range ch {
		data, err := json.Marshal(StampUserMessage(msg, t.options.VerbatimPrompts))
		if err != nil {
			// Skip invalid messages
			continue
		}
		if err := t.Write(string(data) + "\n"); err != nil {
			// Stop if writing fails
			break
		}
	}
}

// applySkillsDefaults computes the effective allowed_tools and setting_sources
// after applying any Skills override.
//
//   - nil skills → no change (caller's AllowedTools and SettingSources are used as-is)
//   - "all"      → inject the bare "Skill" tool; default SettingSources to ["user","project"] when nil
//   - []string   → inject "Skill(name)" for each name; same SettingSources default
//
// Each listed skill name is validated in Connect via validateSkillsOptions
// before being formatted into a rule; invalid Skills values surface as
// errors there, not here. Does not mutate t.options.
func (t *SubprocessTransport) applySkillsDefaults() (allowedTools []string, settingSources []string, settingSourcesSet bool) {
	allowedTools = make([]string, len(t.options.AllowedTools))
	copy(allowedTools, t.options.AllowedTools)

	// settingSourcesSet tracks whether SettingSources was explicitly set on
	// the options (nil = not set, even empty slice = set).
	settingSourcesSet = t.options.SettingSources != nil
	if settingSourcesSet {
		settingSources = make([]string, len(t.options.SettingSources))
		copy(settingSources, t.options.SettingSources)
	}

	if t.options.Skills == nil {
		return
	}

	// Determine the skill entries to inject.
	switch s := t.options.Skills.(type) {
	case string:
		if s == "all" {
			found := false
			for _, tool := range allowedTools {
				if tool == "Skill" {
					found = true
					break
				}
			}
			if !found {
				allowedTools = append(allowedTools, "Skill")
			}
		}
	case []string:
		for _, name := range s {
			pattern := fmt.Sprintf("Skill(%s)", name)
			found := false
			for _, tool := range allowedTools {
				if tool == pattern {
					found = true
					break
				}
			}
			if !found {
				allowedTools = append(allowedTools, pattern)
			}
		}
	}

	// Default setting_sources to ["user","project"] when not explicitly set.
	if !settingSourcesSet {
		settingSources = []string{"user", "project"}
		settingSourcesSet = true
	}

	return
}

// buildCommand constructs the CLI command with arguments. It keeps the
// historical single-value signature for callers that only need the command;
// errors from loading settings are surfaced by buildCommandChecked.
func (t *SubprocessTransport) buildCommand(ctx context.Context) *exec.Cmd {
	cmd, _ := t.buildCommandChecked(ctx)
	return cmd
}

// buildSettingsValue returns the --settings value. Without Sandbox the
// caller's settings pass through untouched. With Sandbox, settings are
// loaded (inline JSON, or a file path resolved against cwd with an
// optional UTF-8 BOM), merged with the sandbox object, and re-encoded.
// Any load failure is an error: launching without the caller's settings
// would drop their permission rules and hooks (Python SDK #1426).
func (t *SubprocessTransport) buildSettingsValue() (string, error) {
	settings := t.options.Settings
	if t.options.Sandbox == nil {
		return settings, nil
	}

	settingsObj := map[string]interface{}{}
	if settings != "" {
		trimmed := strings.TrimSpace(settings)
		raw := trimmed
		if !strings.HasPrefix(trimmed, "{") || !strings.HasSuffix(trimmed, "}") {
			path := trimmed
			if t.cwd != "" && !filepath.IsAbs(path) {
				path = filepath.Join(t.cwd, path)
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			raw = strings.TrimPrefix(string(content), "\ufeff")
		}
		if err := json.Unmarshal([]byte(raw), &settingsObj); err != nil {
			return "", err
		}
		if settingsObj == nil {
			settingsObj = map[string]interface{}{}
		}
	}

	sandboxJSON, err := json.Marshal(t.options.Sandbox)
	if err != nil {
		return "", err
	}
	settingsObj["sandbox"] = json.RawMessage(sandboxJSON)
	merged, err := json.Marshal(settingsObj)
	if err != nil {
		return "", err
	}
	return string(merged), nil
}

// attachedValue returns flag=value. A value that begins with "-" stays bound
// to its flag, so the CLI cannot parse it as a separate option
// (Python SDK #1501).
func attachedValue(flag, value string) string {
	return flag + "=" + value
}

// buildCommandChecked is buildCommand with an error for unloadable settings.
func (t *SubprocessTransport) buildCommandChecked(ctx context.Context) (*exec.Cmd, error) {
	settingsValue, err := t.buildSettingsValue()
	if err != nil {
		// Do not place the raw settings in the message: inline settings can
		// hold secrets.
		return nil, &CLIConnectionError{
			Message: fmt.Sprintf("Failed to load settings: %v", err),
			Cause:   err,
		}
	}

	// -p "" enables print mode (non-interactive). Claude CLI v2.x requires
	// --print for --output-format and --input-format flags to take effect;
	// without it the CLI enters interactive TUI mode.
	args := []string{"-p", "", "--output-format", "stream-json", "--verbose"}

	// System prompt. Precedence: file > custom > plain string > preset
	// append. Snapshot is not a CLI flag — it only travels in the
	// initialize request. All value-carrying options use --flag=value so a
	// dash-leading value can never be parsed as a separate CLI flag
	// (Python SDK #1501).
	if t.options.SystemPromptFile != nil && t.options.SystemPromptFile.Path != "" {
		args = append(args, "--system-prompt-file="+t.options.SystemPromptFile.Path)
	} else if t.options.SystemPromptCustom != nil {
		args = append(args, "--system-prompt="+t.options.SystemPromptCustom.Prompt)
	} else if t.options.SystemPrompt == "" && t.options.SystemPromptPreset == nil {
		args = append(args, "--system-prompt=")
	} else if t.options.SystemPrompt != "" {
		args = append(args, "--system-prompt="+t.options.SystemPrompt)
	} else if t.options.SystemPromptPreset != nil && t.options.SystemPromptPreset.Append != "" {
		args = append(args, "--append-system-prompt="+t.options.SystemPromptPreset.Append)
	}

	// Tools
	if len(t.options.Tools) > 0 {
		args = append(args, attachedValue("--tools", strings.Join(t.options.Tools, ",")))
	} else if t.options.ToolsPreset != nil {
		args = append(args, attachedValue("--tools", "default"))
	}

	// Apply skills defaults: merges skills into allowed_tools and
	// defaults setting_sources when skills are configured.
	effectiveAllowedTools, effectiveSettingSources, effectiveSettingSourcesSet := t.applySkillsDefaults()

	if len(effectiveAllowedTools) > 0 {
		args = append(args, attachedValue("--allowedTools", strings.Join(effectiveAllowedTools, ",")))
	}

	if t.options.MaxTurns > 0 {
		args = append(args, attachedValue("--max-turns", strconv.Itoa(t.options.MaxTurns)))
	}

	if t.options.MaxBudgetUSD > 0 {
		args = append(args, attachedValue("--max-budget-usd", fmt.Sprintf("%.6f", t.options.MaxBudgetUSD)))
	}

	if len(t.options.DisallowedTools) > 0 {
		args = append(args, attachedValue("--disallowedTools", strings.Join(t.options.DisallowedTools, ",")))
	}

	if t.options.TaskBudget != nil {
		args = append(args, attachedValue("--task-budget", strconv.Itoa(*t.options.TaskBudget)))
	}

	if t.options.Model != "" {
		args = append(args, attachedValue("--model", t.options.Model))
	}

	if t.options.FallbackModel != "" {
		args = append(args, attachedValue("--fallback-model", t.options.FallbackModel))
	}

	if len(t.options.Betas) > 0 {
		args = append(args, attachedValue("--betas", strings.Join(t.options.Betas, ",")))
	}

	if t.options.PermissionPromptToolName != "" {
		args = append(args, attachedValue("--permission-prompt-tool", t.options.PermissionPromptToolName))
	}

	if t.options.PermissionMode != "" {
		args = append(args, attachedValue("--permission-mode", t.options.PermissionMode))
	}

	// With a SessionStore, the store decides what to continue: a session it
	// had was already rewritten to --resume before spawn. If --continue is
	// still set here, the store had nothing to continue, so start fresh
	// instead of picking up a local transcript the store never saw
	// (Python SDK #1388).
	if t.options.ContinueConversation && t.options.SessionStore == nil {
		args = append(args, "--continue")
	}

	// Pass these as --flag=value rather than as two argv tokens. The CLI
	// declares --resume with an optional value, so in the two-token form a
	// dash-leading value is not bound to the flag and is instead parsed as
	// a separate CLI flag -- letting an untrusted value inject arbitrary
	// flags. The equals form always binds the value to the flag.
	if t.options.Resume != "" {
		args = append(args, "--resume="+t.options.Resume)
	}

	if t.options.SessionID != "" {
		args = append(args, "--session-id="+t.options.SessionID)
	}

	if settingsValue != "" {
		// Two arguments: Claude Code 2.0.69 and earlier ignore
		// "--settings=<value>". A value starting with "-" can only be a
		// file path, so "./" keeps the same file and stops it being read
		// as an option (Python SDK #1501).
		if strings.HasPrefix(settingsValue, "-") {
			settingsValue = "./" + settingsValue
		}
		args = append(args, "--settings", settingsValue)
	}

	for _, dir := range t.options.AddDirs {
		args = append(args, attachedValue("--add-dir", dir))
	}

	// MCP servers. A raw config wins over the structured map, matching
	// Python's single mcp_servers field. The value stays a second argument,
	// except when it begins with "-" and would be read as a separate flag
	// (Python SDK #1501).
	if t.options.MCPConfig != "" {
		if strings.HasPrefix(t.options.MCPConfig, "-") {
			args = append(args, attachedValue("--mcp-config", t.options.MCPConfig))
		} else {
			args = append(args, "--mcp-config", t.options.MCPConfig)
		}
	} else if len(t.options.MCPServers) > 0 {
		mcpConfig := t.buildMCPConfig()
		if mcpConfig != "" {
			args = append(args, "--mcp-config", mcpConfig)
		}
	}

	if t.options.IncludePartialMessages {
		args = append(args, "--include-partial-messages")
	}

	if t.options.ForkSession {
		args = append(args, "--fork-session")
	}

	// Equals form so the value can never be parsed as a separate flag, even
	// if the CLI's declaration of these options ever changes.
	if t.options.ResumeSessionAt != "" {
		args = append(args, "--resume-session-at="+t.options.ResumeSessionAt)
	}

	// Non-nil, not non-empty: an empty string is forwarded so the CLI rejects
	// it as a malformed declaration instead of the SDK silently disarming the
	// guard the caller believes is armed.
	if t.options.ResumeDropsTurn != nil {
		args = append(args, "--resume-drops-turn="+*t.options.ResumeDropsTurn)
	}

	// Agents
	if len(t.options.Agents) > 0 {
		agentsJSON, _ := json.Marshal(t.options.Agents)
		args = append(args, attachedValue("--agents", string(agentsJSON)))
	}

	// Setting sources — use `=` format so an empty value round-trips correctly.
	// nil SettingSources (and skills == nil) means omit the flag entirely;
	// an explicitly-set empty slice means `--setting-sources=` (clear all sources).
	if effectiveSettingSourcesSet {
		args = append(args, fmt.Sprintf("--setting-sources=%s", strings.Join(effectiveSettingSources, ",")))
	}

	// Plugins
	for _, plugin := range t.options.Plugins {
		if plugin.Type == "local" {
			args = append(args, attachedValue("--plugin-dir", plugin.Path))
		}
	}

	// Extra args
	for flag, value := range t.options.ExtraArgs {
		if value == "" {
			// Boolean flag without value
			args = append(args, fmt.Sprintf("--%s", flag))
		} else if strings.HasPrefix(value, "-") {
			// In the two-token form, a dash-leading value is not bound
			// to its flag when the CLI declares the option with an
			// optional value -- it parses as a separate flag instead
			// (the same injection the --resume change above closes).
			// The equals form always binds.
			args = append(args, fmt.Sprintf("--%s=%s", flag, value))
		} else {
			args = append(args, fmt.Sprintf("--%s", flag), value)
		}
	}

	// Resolve thinking config -> --thinking / --max-thinking-tokens
	// `thinking` takes precedence over the deprecated `max_thinking_tokens`
	if t.options.Thinking != nil {
		switch t.options.Thinking.Type {
		case "adaptive":
			args = append(args, attachedValue("--thinking", "adaptive"))
		case "enabled":
			args = append(args, attachedValue("--max-thinking-tokens", strconv.Itoa(t.options.Thinking.BudgetTokens)))
		case "disabled":
			args = append(args, attachedValue("--thinking", "disabled"))
		}
		// --thinking-display is valid only when thinking is active.
		if t.options.Thinking.Type != "disabled" && t.options.Thinking.Display != "" {
			args = append(args, attachedValue("--thinking-display", t.options.Thinking.Display))
		}
	} else if t.options.MaxThinkingTokens > 0 {
		// Fallback for deprecated option
		args = append(args, attachedValue("--max-thinking-tokens", strconv.Itoa(t.options.MaxThinkingTokens)))
	}

	// Session mirror — enable when a SessionStore is configured.
	if t.options.SessionStore != nil {
		args = append(args, "--session-mirror")
	}

	// Strict MCP config — only use MCP servers from --mcp-config.
	if t.options.StrictMCPConfig {
		args = append(args, "--strict-mcp-config")
	}

	// Include hook events — emit hook lifecycle events in the message stream.
	if t.options.IncludeHookEvents {
		args = append(args, "--include-hook-events")
	}

	// Sandbox travels inside the merged --settings value above, as it does
	// in the Python SDK. The CLI has no --sandbox flag.

	// Effort
	if t.options.Effort != "" {
		args = append(args, attachedValue("--effort", t.options.Effort))
	}

	// Output format (JSON schema)
	if t.options.OutputFormat != nil {
		if t.options.OutputFormat["type"] == "json_schema" {
			if schema, ok := t.options.OutputFormat["schema"]; ok {
				schemaJSON, _ := json.Marshal(schema)
				args = append(args, attachedValue("--json-schema", string(schemaJSON)))
			}
		}
	}

	// Input format - always use stream-json mode for consistency
	// (matching Python SDK behavior where prompts are sent via stdin)
	args = append(args, "--input-format", "stream-json")

	cmd := exec.CommandContext(ctx, t.cliPath, args...)

	// Set environment: inherit → default ENTRYPOINT → user env → SDK required.
	// Filter out CLAUDECODE so SDK-spawned subprocesses don't think
	// they're running inside a Claude Code parent.
	env := withoutCLAUDECODE(os.Environ())
	// An active span replaces any stale inherited W3C context. Scrub the
	// inherited entries now, before options.Env is appended, so an explicit
	// caller value remains the only value for its key.
	carrier := traceCarrier(ctx)
	if carrier != nil {
		for _, key := range []string{traceParentEnv, traceStateEnv} {
			env = withoutEnvKey(env, key)
		}
	}
	env = append(env, "CLAUDE_CODE_ENTRYPOINT=sdk-go")
	// Ask the CLI for the session_state_changed frames the SDK reads to tell
	// when a run is over — unless the caller chose a value for the variable,
	// in any letter case, in either the inherited process env or options.Env.
	// Scanning BOTH sources is load-bearing: options.Env is appended after
	// the inherited env below, so appending "=1" unconditionally would
	// clobber a caller's "0" opt-out riding in options.Env.
	// CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS is never set by the SDK; it stays
	// the caller's own opt-in to seeing the frames.
	if !sessionStateEnvChosen(env, t.options.Env) {
		env = append(env, sdkReadsSessionStateEnv+"=1")
	}
	for k, v := range t.options.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	// A derived label names an outer SDK session's app. Never pass it on,
	// whether it came from the process env or from options.Env.
	env = withoutEnvKey(env, derivedClientAppEnv)
	// ClientApp wins over a value in Env. A pointer to "" is an explicit
	// opt-out, so the key is still set. Appending last makes it the value
	// os/exec keeps when a key appears more than once (Python SDK #1432).
	if t.options.ClientApp != nil {
		env = append(env, explicitClientAppEnv+"="+*t.options.ClientApp)
	}
	// Propagate the active W3C trace context so CLI spans parent under the
	// caller's distributed trace (Python SDK subprocess_cli.py). No active
	// span is a no-op; explicit options.Env values win.
	for k, v := range carrier {
		key := strings.ToUpper(k)
		if _, set := t.options.Env[key]; set {
			continue
		}
		env = append(env, key+"="+v)
	}
	if t.cwd != "" {
		env = append(env, fmt.Sprintf("PWD=%s", t.cwd))
	}
	if t.options.EnableFileCheckpointing {
		env = append(env, "CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING=true")
	}
	// CLAUDE_AGENT_SDK_VERSION is always set by the SDK and cannot be
	// overridden by user-provided env (matches Python SDK behavior).
	env = append(env, fmt.Sprintf("CLAUDE_AGENT_SDK_VERSION=%s", sdkVersion))

	cmd.Env = env

	return cmd, nil
}

// traceCarrier returns the active W3C trace context, or nil when no span is
// active. Go's global propagator is a no-op until configured, so fall back to
// W3C TraceContext when it injects nothing.
func traceCarrier(ctx context.Context) propagation.MapCarrier {
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	if _, ok := carrier["traceparent"]; !ok {
		propagation.TraceContext{}.Inject(ctx, carrier)
	}
	if _, ok := carrier["traceparent"]; !ok {
		return nil
	}
	return carrier
}

// withoutEnvKey removes every entry whose key equals key. os/exec keeps the
// last value for a repeated key, so removal is the only way to stop an
// inherited value from reaching the child.
func withoutEnvKey(env []string, key string) []string {
	prefix := key + "="
	filtered := make([]string, 0, len(env))
	for _, e := range env {
		if !strings.HasPrefix(e, prefix) {
			filtered = append(filtered, e)
		}
	}
	return filtered
}

// withoutCLAUDECODE returns env with any CLAUDECODE entry removed, so
// SDK-spawned subprocesses don't think they're running inside a Claude Code
// parent. The real child uses it.
func withoutCLAUDECODE(env []string) []string {
	filtered := make([]string, 0, len(env))
	for _, e := range env {
		if !strings.HasPrefix(e, "CLAUDECODE=") {
			filtered = append(filtered, e)
		}
	}
	return filtered
}

// sessionStateEnvChosen reports whether any entry already names the
// CLAUDE_CODE_SDK_READS_SESSION_STATE variable, comparing
// case-insensitively so an opt-out is honored in any letter case: inherited
// process env entries ("KEY=VALUE" strings) and options.Env keys are both
// scanned, because Go appends options.Env after the inherited env and an
// unconditional SDK entry would win positionally over a caller's value.
func sessionStateEnvChosen(inheritedEnv []string, userEnv map[string]string) bool {
	for _, entry := range inheritedEnv {
		key := entry
		if i := strings.IndexByte(entry, '='); i >= 0 {
			key = entry[:i]
		}
		if strings.ToUpper(key) == sdkReadsSessionStateEnv {
			return true
		}
	}
	for key := range userEnv {
		if strings.ToUpper(key) == sdkReadsSessionStateEnv {
			return true
		}
	}
	return false
}

// buildMCPConfig builds the MCP configuration JSON.
func (t *SubprocessTransport) buildMCPConfig() string {
	servers := make(map[string]interface{})

	for name, config := range t.options.MCPServers {
		if configMap, ok := config.(map[string]interface{}); ok {
			serverType, _ := configMap["type"].(string)
			switch serverType {
			case "sdk":
				// SDK servers: pass type and name only
				servers[name] = map[string]interface{}{
					"type": "sdk",
					"name": configMap["name"],
				}
			default:
				// Pass through other server configs
				servers[name] = configMap
			}
		}
	}

	if len(servers) == 0 {
		return ""
	}

	config := map[string]interface{}{
		"mcpServers": servers,
	}
	configJSON, _ := json.Marshal(config)
	return string(configJSON)
}

// sendError delivers err on the errors channel without ever parking the
// read goroutine forever: a consumer that stops draining leaves the buffer
// full, and a plain blocking send would leak the reader — the same class
// the messages send in readStdout guards against. Close() closes closedCh
// to release a parked send (the error is dropped, matching the
// messages-channel escape hatch); on a live transport the send behaves
// exactly like a plain blocking send. A nil closedCh (test double
// constructed in place) is never ready, which degrades to today's
// blocking send.
func (t *SubprocessTransport) sendError(err error) {
	select {
	case t.errors <- err:
	case <-t.closedCh:
	}
}

// readStdout reads and parses JSON messages from stdout.
func (t *SubprocessTransport) readStdout() {
	defer close(t.messages)
	defer close(t.errors)

	scanner := bufio.NewScanner(t.stdout)
	scanner.Buffer(make([]byte, t.maxBufferSize), t.maxBufferSize)

	var jsonBuffer strings.Builder

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Skip non-JSON lines (e.g. [SandboxDebug]) when not
		// mid-parse — they corrupt the buffer otherwise.
		if jsonBuffer.Len() == 0 && !strings.HasPrefix(line, "{") {
			continue
		}

		jsonBuffer.WriteString(line)

		if jsonBuffer.Len() > t.maxBufferSize {
			t.sendError(&BufferOverflowError{BufferSize: jsonBuffer.Len(), Limit: t.maxBufferSize})
			jsonBuffer.Reset()
			continue
		}

		var data map[string]interface{}
		if err := json.Unmarshal([]byte(jsonBuffer.String()), &data); err != nil {
			continue
		}

		jsonBuffer.Reset()

		// The CLI reports its version in the first system/init frame. Check
		// it before the frame reaches callers (Python SDK v0.2.181).
		t.checkCLIVersion(data)

		t.closeMu.Lock()
		closed := t.closed
		t.closeMu.Unlock()
		if !closed {
			// The escape hatch matters, not the buffer: with the consumer
			// gone this send would park the read goroutine forever. Close()
			// closes closedCh to release it. On a live transport the send
			// behaves exactly like a plain blocking send — no message is
			// dropped while the channel is being consumed. A nil closedCh
			// (test double constructed in place) is never ready, which
			// degrades to today's blocking send.
			select {
			case t.messages <- data:
			case <-t.closedCh:
			}
		}
	}

	if err := scanner.Err(); err != nil {
		if err == bufio.ErrTooLong {
			t.sendError(&BufferOverflowError{BufferSize: t.maxBufferSize, Limit: t.maxBufferSize})
		} else {
			t.sendError(&JSONDecodeError{Line: jsonBuffer.String(), Cause: err})
		}
	}

	if err := t.waitForProcessExit(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			t.exitError = &ProcessError{Message: "command failed", ExitCode: exitErr.ExitCode()}
			t.sendError(t.exitError)
		}
	}
}

// waitForProcessExit reaps the child exactly once. Concurrent callers
// (readStdout's teardown and Close's graceful-shutdown path) serialize on
// waitMu; later callers block until the first Wait finishes and then return
// the stored result instead of racing inside os/exec.Cmd.Wait, which is not
// safe for concurrent use.
func (t *SubprocessTransport) waitForProcessExit() error {
	t.waitMu.Lock()
	defer t.waitMu.Unlock()
	if t.waitCalled {
		return t.waitErr
	}
	t.waitCalled = true
	t.waitErr = t.process.Wait()
	return t.waitErr
}

// readStderr reads stderr output.
// Each line is delivered to the StderrCallback if set. A panic in the
// user-provided callback is recovered per-line so a failing callback does not
// terminate the loop and silently drop every subsequent stderr line for the
// rest of the session.
func (t *SubprocessTransport) readStderr() {
	scanner := bufio.NewScanner(t.stderr)
	for scanner.Scan() {
		line := scanner.Text()
		if t.options.StderrCallback != nil {
			// Isolate per-line so a panic in the user's callback doesn't
			// kill the read loop.
			func() {
				defer func() {
					if r := recover(); r != nil {
						// Log and continue reading subsequent lines.
					}
				}()
				t.options.StderrCallback(line)
			}()
		}
	}
}

// Write sends data to the CLI stdin.
func (t *SubprocessTransport) Write(data string) error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	if !t.ready {
		return &CLIConnectionError{Message: "transport is not ready for writing"}
	}

	if t.stdin == nil {
		return &CLIConnectionError{Message: "stdin is closed"}
	}

	if t.exitError != nil {
		return &CLIConnectionError{Message: "process has exited", Cause: t.exitError}
	}

	_, err := t.stdin.Write([]byte(data))
	if err != nil {
		return &CLIConnectionError{Message: "failed to write to stdin", Cause: err}
	}

	return nil
}

// ReadMessages returns the channel of parsed JSON messages.
func (t *SubprocessTransport) ReadMessages() <-chan map[string]interface{} {
	return t.messages
}

// Errors returns the channel for transport errors.
func (t *SubprocessTransport) Errors() <-chan error {
	return t.errors
}

// EndInput closes the stdin stream.
func (t *SubprocessTransport) EndInput() error {
	t.writeMu.Lock()
	defer t.writeMu.Unlock()

	if t.stdin != nil {
		err := t.stdin.Close()
		t.stdin = nil
		return err
	}
	return nil
}

// Close terminates the connection and cleans up resources.
func (t *SubprocessTransport) Close() error {
	t.closeMu.Lock()
	wasClosed := t.closed
	t.closed = true
	// Release a readStdout parked on a full messages channel (see the send
	// in readStdout) so an abandoned transport does not leak its reader.
	// Gated by the closed flag so the channel closes exactly once; a nil
	// closedCh (test double constructed in place) is skipped.
	if !wasClosed && t.closedCh != nil {
		close(t.closedCh)
	}
	t.closeMu.Unlock()

	t.ready = false
	t.EndInput()

	// Wait for graceful shutdown after stdin EOF, then terminate if needed.
	// The subprocess needs time to flush its session file after receiving
	// EOF on stdin. Without this grace period, SIGTERM can interrupt the
	// write and cause the last assistant message to be lost.
	if t.process != nil && t.process.Process != nil {
		done := make(chan struct{})
		go func() {
			// Returns immediately if the process was already reaped (e.g.
			// by readStdout's teardown).
			t.waitForProcessExit()
			close(done)
		}()

		select {
		case <-done:
			// Process exited gracefully
		case <-time.After(5 * time.Second):
			// Graceful shutdown timed out — send SIGTERM
			t.process.Process.Signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				// SIGTERM timed out — force kill
				t.process.Process.Kill()
				<-done
			}
		}
	}

	return nil
}

// IsReady returns true if the transport is ready for communication.
func (t *SubprocessTransport) IsReady() bool {
	return t.ready
}
