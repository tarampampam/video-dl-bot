package app

import (
	"os"
	"strconv"
)

type evnVar string

// String returns the string representation of the environment variable.
func (e evnVar) String() string { return string(e) }

// envOrStr returns the value of the named environment variable, or fallback if it is unset.
func envOrStr(name evnVar, fallback string) string {
	if v, ok := os.LookupEnv(name.String()); ok {
		return v
	}

	return fallback
}

// envOrUint returns the parsed uint from the named environment variable, or fallback if the variable is unset or
// its value is not a valid uint.
func envOrUint(name evnVar, fallback uint) uint {
	v, ok := os.LookupEnv(name.String())
	if !ok {
		return fallback
	}

	u, err := strconv.ParseUint(v, 10, 64)
	if err != nil {
		return fallback
	}

	return uint(u)
}

// envOrBool returns the parsed bool from the named environment variable, or fallback if the variable is unset or
// its value is not a valid bool.
func envOrBool(name evnVar, fallback bool) bool {
	v, ok := os.LookupEnv(name.String())
	if !ok {
		return fallback
	}

	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}

	return b
}
