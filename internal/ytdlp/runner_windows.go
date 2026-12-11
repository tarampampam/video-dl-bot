package ytdlp

// The process runner kills the whole child process group via syscall.Kill(-pgid, SIGKILL), which has no
// drop-in Windows equivalent. Windows is unsupported by design, this fail the build loudly.
//
// The undefined function below is intentional - it produces a readable compile error naming the reason.
func init() { this_app_requires_a_unix_platform() } //nolint:all
