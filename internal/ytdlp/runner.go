package ytdlp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"
)

// ErrKilled is reported (wrapped) when the process was terminated by a signal that did not originate from the context
// (ctx cancellation surfaces ctx.Err() instead) - e.g. the OOM killer.
var ErrKilled = errors.New("process killed by signal")

// Runner executes an external binary with the given arguments. It isolates process-lifecycle handling (process group,
// killing the whole child tree on ctx cancellation, stderr capture) from the caller.
type Runner interface {
	Run(ctx context.Context, bin string, args []string, opts ...RunOption) error
}

// ExitError is returned when the process exited with a non-zero status code. It carries the captured stderr so a
// domain layer can map the code and parse the output.
//
// Detect it with [errors.AsType]:
//
//	if ee, ok := errors.AsType[*ytdlp.ExitError](err); ok {
//		_ = ee.Code   // process exit code
//		_ = ee.Stderr // captured stderr
//	}
type ExitError struct {
	Code   int    // process exit status code
	Stderr []byte // whatever the process wrote to stderr
}

var _ error = (*ExitError)(nil) // ensure interface compliance

// Error implements the error interface.
func (e *ExitError) Error() string { return fmt.Sprintf("process exited with code %d", e.Code) }

// runOptions is the resolved per-call configuration (see RunOption).
type runOptions struct {
	stdout    io.Writer
	env       []string
	cleanEnv  bool
	waitDelay time.Duration
}

// RunOption configures a single [Runner.Run] call.
type RunOption func(*runOptions)

// WithStdout streams the process stdout into w. Without it, stdout is discarded.
func WithStdout(w io.Writer) RunOption { return func(c *runOptions) { c.stdout = w } }

// WithEnv adds environment variables for the process, each of the form "key=value". They are applied on top of
// whatever the process would otherwise get (the parent environment, unless WithCleanEnv(true) is set) and override
// duplicate keys. Repeatable - entries accumulate across calls.
func WithEnv(env ...string) RunOption { return func(c *runOptions) { c.env = append(c.env, env...) } }

// WithCleanEnv controls whether the process inherits the parent environment. When clean is true it does not - the
// process sees only the variables passed via WithEnv (none means an empty environment). Default is false (inherit).
func WithCleanEnv(clean bool) RunOption { return func(c *runOptions) { c.cleanEnv = clean } }

// WithWaitDelay bounds how long Run may block in cmd.Wait after the process is done (default 10s; the stdlib default
// is 0, meaning "wait forever").
//
// It matters because a spawned binary may fork children that inherit its stdout/stderr pipes. If the process exits
// (or we SIGKILL it on ctx cancel) but such a child stays alive holding a pipe open, cmd.Wait blocks waiting for an
// EOF that never comes. Once the delay elapses, exec kills the process and closes the pipes so Run returns instead
// of hanging. See [exec.Cmd.WaitDelay].
func WithWaitDelay(d time.Duration) RunOption {
	return func(c *runOptions) {
		if d >= 0 {
			c.waitDelay = d
		}
	}
}

// DefaultRunner runs a binary in its own process group and, on context cancellation or timeout, SIGKILLs the whole
// group so no child survives. It is stateless - the zero value is ready to use and safe for concurrent calls.
type DefaultRunner struct{}

var _ Runner = DefaultRunner{} // ensure interface compliance

// Run executes bin with args. Failures let the caller discriminate:
//   - failed to start        -> wraps the underlying exec error
//   - non-zero exit code     -> *ExitError       ([errors.AsType])
//   - ctx canceled/timed out -> wraps ctx.Err()  ([errors.Is] with context.*)
//   - killed by a signal     -> wraps ErrKilled  ([errors.Is])
func (DefaultRunner) Run(ctx context.Context, bin string, args []string, opts ...RunOption) error {
	const defaultWaitDelay = 10 * time.Second

	cfg := runOptions{waitDelay: defaultWaitDelay}
	for _, opt := range opts {
		opt(&cfg)
	}

	var stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdout = cfg.stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = cfg.waitDelay // backstop so Wait can't hang on orphaned child pipes (see WithWaitDelay)

	// a nil cmd.Env inherits the parent, so set it only when departing from that
	switch {
	case cfg.cleanEnv && len(cfg.env) > 0:
		cmd.Env = cfg.env // only the provided vars
	case cfg.cleanEnv:
		cmd.Env = []string{} // clean but no vars: empty, non-nil so exec won't inherit the parent
	case len(cfg.env) > 0:
		cmd.Env = append(cmd.Environ(), cfg.env...) // parent env plus the provided vars (which win on conflict)
	}

	// run in a dedicated process group and SIGKILL the whole group once ctx is done, so children die with it
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}

		// -pid == -pgid thanks to Setpgid; the "-" targets the whole group.
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return err // ESRCH = the group is already gone
		}

		return nil
	}

	err := cmd.Run()
	if err == nil {
		return nil
	}

	if ctxErr := ctx.Err(); ctxErr != nil { // context cause wins ([errors.Is]-friendly)
		return fmt.Errorf("exec %q: %w", bin, ctxErr)
	}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		if ws, isWS := exitErr.Sys().(syscall.WaitStatus); isWS && ws.Signaled() {
			return fmt.Errorf("exec %q: %w", bin, ErrKilled)
		}

		return &ExitError{Code: exitErr.ExitCode(), Stderr: stderr.Bytes()}
	}

	return fmt.Errorf("exec %q: %w", bin, err) // failed to start, etc.
}
