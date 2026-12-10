package fileshare_test

import (
	"bytes"
	"testing"

	"gh.tarampamp.am/video-dl-bot/v2/internal/fileshare"
)

func TestFileBin_Upload(t *testing.T) {
	t.Parallel()

	data := bytes.NewReader([]byte("Hello, World!"))

	u, err := fileshare.NewFileBin().Upload(t.Context(), data, "hello!@#$%^&*().txt")

	t.Log("Error:", err)
	t.Log("URL:", u)
}
