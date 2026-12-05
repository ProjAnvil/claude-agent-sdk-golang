package claude

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// warningRecorder collects typed advisories from a goroutine-safe callback.
type warningRecorder struct {
	mu    sync.Mutex
	items []CanUseToolShadowedWarning
}

func (r *warningRecorder) record(w CanUseToolShadowedWarning) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items = append(r.items, w)
}

func (r *warningRecorder) snapshot() []CanUseToolShadowedWarning {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]CanUseToolShadowedWarning(nil), r.items...)
}

// TestConnectEmitsWarning mirrors Python's TestConnectEmitsWarning:
// Connect() emits the advisory exactly once for a shadowed config.
func TestConnectEmitsWarning(t *testing.T) {
	buf := captureSlog(t)
	rec := &warningRecorder{}
	opts := &ClaudeAgentOptions{
		CanUseTool:      noopCanUseTool,
		AllowedTools:    []string{"Read"},
		Transport:       newGapTransport(),
		WarningCallback: rec.record,
	}
	client := NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()

	got := rec.snapshot()
	if len(got) != 1 {
		t.Fatalf("WarningCallback called %d times, want 1", len(got))
	}
	if !strings.Contains(got[0].Message, "Read") {
		t.Errorf("warning = %q, want tool name", got[0].Message)
	}
	if buf.Len() != 0 {
		t.Errorf("callback must replace slog output, got: %s", buf.String())
	}
}

// TestConnectSilentForNonShadowed mirrors Python's
// test_connect_silent_for_non_shadowed_config.
func TestConnectSilentForNonShadowed(t *testing.T) {
	captureSlog(t)
	rec := &warningRecorder{}
	opts := &ClaudeAgentOptions{
		CanUseTool:      noopCanUseTool,
		AllowedTools:    []string{"Bash(ls:*)"},
		Transport:       newGapTransport(),
		WarningCallback: rec.record,
	}
	client := NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	defer client.Close()
	if got := rec.snapshot(); len(got) != 0 {
		t.Errorf("WarningCallback called %d times, want 0", len(got))
	}
}

var errStopBeforeConnect = errors.New("stop before connect")

func newStopBeforeConnectTransport() *MockTransport {
	m := newMockTransport()
	m.ConnectFunc = func(context.Context) error { return errStopBeforeConnect }
	return m
}

// TestQueryEmitsWarning mirrors Python's TestQueryEmitsWarning: query()
// emits the advisory before the transport connects.
func TestQueryEmitsWarning(t *testing.T) {
	captureSlog(t)
	rec := &warningRecorder{}
	opts := &ClaudeAgentOptions{
		CanUseTool:      noopCanUseTool,
		PermissionMode:  PermissionModeBypassPermissions,
		WarningCallback: rec.record,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	msgs, errs := QueryWithTransport(ctx, "hi", opts, newStopBeforeConnectTransport())
	stopped := false
	for msgs != nil || errs != nil {
		select {
		case _, ok := <-msgs:
			if !ok {
				msgs = nil
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if errors.Is(err, errStopBeforeConnect) {
				stopped = true
			}
		case <-ctx.Done():
			t.Fatal("QueryWithTransport did not finish")
		}
	}
	if !stopped {
		t.Error("transport did not stop before connect")
	}
	got := rec.snapshot()
	if len(got) != 1 {
		t.Fatalf("WarningCallback called %d times, want 1", len(got))
	}
	if !strings.Contains(got[0].Message, "bypassPermissions") {
		t.Errorf("warning = %q, want bypassPermissions", got[0].Message)
	}
}

// TestQuerySilentForNonShadowed mirrors Python's
// test_query_silent_for_non_shadowed_config.
func TestQuerySilentForNonShadowed(t *testing.T) {
	captureSlog(t)
	rec := &warningRecorder{}
	opts := &ClaudeAgentOptions{
		CanUseTool:      noopCanUseTool,
		PermissionMode:  PermissionModeDefault,
		AllowedTools:    []string{"Bash(ls:*)"},
		WarningCallback: rec.record,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	msgs, errs := QueryWithTransport(ctx, "hi", opts, newStopBeforeConnectTransport())
	for msgs != nil || errs != nil {
		select {
		case _, ok := <-msgs:
			if !ok {
				msgs = nil
			}
		case _, ok := <-errs:
			if !ok {
				errs = nil
			}
		case <-ctx.Done():
			t.Fatal("QueryWithTransport did not finish")
		}
	}
	if got := rec.snapshot(); len(got) != 0 {
		t.Errorf("WarningCallback called %d times, want 0", len(got))
	}
}

// TestConstructionIsSilent mirrors Python's TestConstructionIsSilent:
// constructing and cloning options must not emit the advisory.
func TestConstructionIsSilent(t *testing.T) {
	buf := captureSlog(t)
	opts := &ClaudeAgentOptions{
		CanUseTool:     noopCanUseTool,
		PermissionMode: PermissionModeBypassPermissions,
		AllowedTools:   []string{"Read"},
	}
	clone := *opts
	if clone.CanUseTool == nil {
		t.Error("clone lost CanUseTool")
	}
	if buf.Len() != 0 {
		t.Errorf("construction emitted a warning: %s", buf.String())
	}
}
