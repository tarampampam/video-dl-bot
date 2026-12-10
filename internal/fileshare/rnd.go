package fileshare

import "math/rand/v2"

const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// stringWithCharset builds a random string of length n from charset (not cryptographically secure).
func stringWithCharset(n int, charset string) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[rand.IntN(len(charset))]
	}

	return string(b)
}

// randomString returns a random [a-zA-Z0-9] string of length n.
func randomString(n int) string { return stringWithCharset(n, charset) }
