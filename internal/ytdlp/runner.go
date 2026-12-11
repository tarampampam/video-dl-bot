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

// Error implements the error interface.
func (e *ExitError) Error() string { return fmt.Sprintf("process exited with code %d", e.Code) }

// runOptions is the resolved per-call configuration (see RunOption).
type runOptions struct {
	stdout    io.Writer
	waitDelay time.Duration
}

// RunOption configures a single [Runner.Run] call.
type RunOption func(*runOptions)

// WithStdout streams the process stdout into w. Without it, stdout is discarded.
func WithStdout(w io.Writer) RunOption { return func(c *runOptions) { c.stdout = w } }

// WithWaitDelay overrides the grace period that bounds how long Run blocks inside cmd.Wait once the process is
// considered done (default - 10s). The stdlib default for this is 0, which means "wait forever".
//
// Why it exists - when executed app spawns children processes that inherit its stdout/stderr pipes. If the process
// exits (or we SIGKILL it on ctx cancel) but a children stays alive still holding a pipe open, cmd.Wait keeps
// reading that pipe waiting for EOF. which never arrives while the grandchild lives, so Run would hang forever.
// WaitDelay is the backstop - once it elapses, exec force-kills the process and closes the pipes, so Run returns
// instead of hanging. See [exec.Cmd.WaitDelay].
func WithWaitDelay(d time.Duration) RunOption {
	return func(c *runOptions) {
		if d >= 0 {
			c.waitDelay = d
		}
	}
}

// DefaultRunner runs a binary in its own process group and, on context cancellation or timeout, SIGKILLs the whole
// group so no child survives (at least, I believe so).
// It is stateless - the zero value is ready to use and safe for concurrent calls.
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
