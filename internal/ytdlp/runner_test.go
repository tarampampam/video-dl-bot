package ytdlp_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"gh.tarampamp.am/video-dl-bot/v2/internal/testutil/assert"
	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

func TestDefaultRunner_Run(t *testing.T) {
	t.Parallel()

	var runner ytdlp.DefaultRunner // zero value is usable

	t.Run("success streams stdout", func(t *testing.T) {
		t.Parallel()

		var stdout bytes.Buffer

		err := runner.Run(t.Context(), "go", []string{"env", "GOOS"}, ytdlp.WithStdout(&stdout))
		assert.NoError(t, err)
		assert.Contains(t, stdout.String(), runtime.GOOS)
	})

	t.Run("non-zero exit yields ExitError with captured stderr", func(t *testing.T) {
		t.Parallel()

		err := runner.Run(t.Context(), "go", []string{"this-subcommand-does-not-exist"})

		ee, ok := errors.AsType[*ytdlp.ExitError](err)
		assert.True(t, ok)
		assert.Equal(t, 2, ee.Code) // go reports usage errors as exit code 2
		assert.Contains(t, ee.Stderr, "this-subcommand-does-not-exist")
		assert.Contains(t, ee.Stderr, "unknown command")
		assert.ErrorContains(t, err, "exited with code 2")
	})

	t.Run("missing binary fails to start", func(t *testing.T) {
		t.Parallel()

		err := runner.Run(t.Context(), "no-such-binary", nil)
		assert.ErrorIs(t, err, exec.ErrNotFound)

		_, ok := errors.AsType[*ytdlp.ExitError](err) // a start failure is not an exit
		assert.False(t, ok)
	})

	t.Run("cancel kills the whole process tree", func(t *testing.T) {
		t.Parallel()

		// `go run` compiles the source and runs it as a child process, so killing only the leader would orphan the real
		// program - observing the child die proves the whole process group is taken down
		pidFile := filepath.Join(t.TempDir(), "pid")
		ctx, cancel := context.WithCancel(t.Context())

		errCh := make(chan error, 1)
		go func() {
			errCh <- runner.Run(ctx, "go",
				[]string{"run", writeProgram(t, sleeperSrc), pidFile},
				ytdlp.WithWaitDelay(5*time.Second),
			)
		}()

		childPID := waitForPID(t, pidFile) // the child is alive once it reported its pid

		cancel()

		select {
		case err := <-errCh:
			assert.ErrorIs(t, err, context.Canceled)
		case <-time.After(30 * time.Second):
			t.Fatal("Run did not return after cancel")
		}

		assertProcessGone(t, childPID)
	})

	t.Run("context deadline aborts the run", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		err := runner.Run(ctx, "go", []string{"run", writeProgram(t, sleeperSrc)})
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("WithEnv augments the inherited environment", func(t *testing.T) {
		t.Parallel()

		var stdout bytes.Buffer

		err := runner.Run(t.Context(), "go",
			[]string{"run", writeProgram(t, printEnvSrc)},
			ytdlp.WithStdout(&stdout),
			ytdlp.WithEnv("VIDEO_DL_SENTINEL=present"),
		)
		assert.NoError(t, err)

		env := envKeys(stdout.String())
		assert.Equal(t, "present", env["VIDEO_DL_SENTINEL"]) // our var is there
		assert.NotEmpty(t, env["HOME"])                      // and the parent env was inherited
	})

	t.Run("WithCleanEnv drops the inherited environment", func(t *testing.T) {
		t.Parallel()

		// a parent var we deliberately do not pass through: PATH is excluded because
		// `go run` re-adds it, HOME because we pass it for go's build cache
		absent := parentEnvKey(t)

		var stdout bytes.Buffer

		err := runner.Run(t.Context(), "go",
			[]string{"run", writeProgram(t, printEnvSrc)},
			ytdlp.WithStdout(&stdout),
			ytdlp.WithCleanEnv(true),
			ytdlp.WithEnv("HOME="+os.Getenv("HOME"), "VIDEO_DL_SENTINEL=clean"),
		)
		assert.NoError(t, err)

		env := envKeys(stdout.String())
		assert.Equal(t, "clean", env["VIDEO_DL_SENTINEL"]) // our var survived
		assert.Empty(t, env[absent])                       // the parent var did not leak in
	})
}

// --------------------------------------------------------------------------------------------------------------------

// sleeperSrc records its pid (when given a path argument) and then sleeps far longer than any test.
const sleeperSrc = `package main

import (
	"os"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) > 1 {
		_ = os.WriteFile(os.Args[1], []byte(strconv.Itoa(os.Getpid())), 0o600)
	}

	time.Sleep(time.Hour)
}
`

// printEnvSrc prints its environment, one "key=value" per line, to stdout.
const printEnvSrc = `package main

import (
	"fmt"
	"os"
)

func main() {
	for _, e := range os.Environ() {
		fmt.Println(e)
	}
}
`

// writeProgram writes src as a Go source file under a temp dir and returns its path.
func writeProgram(t *testing.T, src string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "main.go")
	assert.NoError(t, os.WriteFile(path, []byte(src), 0o600))

	return path
}

// eventually polls cond every 20ms until it returns true or timeout elapses.
func eventually(timeout time.Duration, cond func() bool) bool {
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return true
		}
	}

	return false
}

// waitForPID polls path until the child writes its pid there.
func waitForPID(t *testing.T, path string) int {
	t.Helper()

	var pid int

	ok := eventually(30*time.Second, func() bool {
		b, err := os.ReadFile(path)
		if err != nil || len(b) == 0 {
			return false
		}

		pid, err = strconv.Atoi(string(b))

		return err == nil
	})
	if !ok {
		t.Fatal("child never reported its pid")
	}

	return pid
}

// assertProcessGone fails unless pid stops existing. SIGKILL is asynchronous and the orphaned child is reaped by
// init, so it polls rather than checking once.
func assertProcessGone(t *testing.T, pid int) {
	t.Helper()

	gone := eventually(10*time.Second, func() bool {
		return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
	})
	if !gone {
		t.Fatalf("process %d still alive after cancel - the tree was not killed", pid)
	}
}

// envKeys parses "key=value" lines into a map.
func envKeys(s string) map[string]string {
	m := make(map[string]string)

	for line := range strings.SplitSeq(strings.TrimSpace(s), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			m[k] = v
		}
	}

	return m
}

// parentEnvKey returns a non-empty variable from the parent environment safe to assert absent under a clean env:
// PATH (re-added by `go run`) and HOME (passed through for the build cache) are excluded.
func parentEnvKey(t *testing.T) string {
	t.Helper()

	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok && v != "" && k != "PATH" && k != "HOME" {
			return k
		}
	}

	t.Skip("no suitable parent env var to test against")

	return ""
}
