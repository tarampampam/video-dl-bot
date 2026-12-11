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
				[]string{"run", writeSleeper(t), pidFile},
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

		err := runner.Run(ctx, "go", []string{"run", writeSleeper(t)})
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

// writeSleeper writes a program that records its pid (when given a path argument) and then sleeps far longer than
// any test, returning its source path.
func writeSleeper(t *testing.T) string {
	t.Helper()

	const src = `package main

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

	path := filepath.Join(t.TempDir(), "sleeper.go")
	assert.NoError(t, os.WriteFile(path, []byte(src), 0o600))

	return path
}

// waitForPID polls path until the child writes its pid there.
func waitForPID(t *testing.T, path string) int {
	t.Helper()

	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		b, err := os.ReadFile(path)
		if err != nil || len(b) == 0 {
			continue
		}

		pid, convErr := strconv.Atoi(string(b))
		assert.NoError(t, convErr)

		return pid
	}

	t.Fatal("child never reported its pid")

	return 0
}

// assertProcessGone fails unless pid stops existing. SIGKILL is asynchronous and the orphaned child is reaped by
// init, so it polls rather than checking once.
func assertProcessGone(t *testing.T, pid int) {
	t.Helper()

	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return // no such process
		}
	}

	t.Fatalf("process %d still alive after cancel - the tree was not killed", pid)
}
