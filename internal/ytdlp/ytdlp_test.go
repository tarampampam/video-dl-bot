package ytdlp_test

import (
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/ytdlp"
)

func TestVersion_TODO_REMOVE_ME(t *testing.T) {
	t.Parallel()

	ver, err := ytdlp.New().Version(t.Context())

	t.Log("err:", err)
	t.Log("version:", ver)
}
