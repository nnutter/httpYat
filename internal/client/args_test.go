package client

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestInputArgsNamedRequest(t *testing.T) {
	in := Input{
		File: "api.http",
		Line: 12,
		Name: "listUsers",
		Vars: map[string]string{"id": "3", "host": "https://example.com"},
	}
	got := in.args(30 * time.Second)
	want := []string{
		"send", "--json", "--raw", "--output", "response", "--no-color",
		"--timeout", "30000",
		"-n", "listUsers",
		"api.http",
		"--var", "host=https://example.com",
		"--var", "id=3",
	}
	require.Equal(t, want, got)
}

func TestInputArgsFilePrecedesVars(t *testing.T) {
	// httpyac declares --var as variadic, so it swallows any following
	// argument; the file must come first or it is eaten as a var value.
	in := Input{File: "api.http", Line: 1, Vars: map[string]string{"id": "3"}}
	got := in.args(0)
	file := slices.Index(got, "api.http")
	flag := slices.Index(got, "--var")
	require.GreaterOrEqual(t, file, 0)
	require.GreaterOrEqual(t, flag, 0)
	require.LessOrEqual(t, file, flag)
}

func TestInputArgsLineIsZeroBased(t *testing.T) {
	in := Input{File: "a.http", Line: 1}
	got := in.args(0)
	require.Contains(t, got, "-l")
	i := slices.Index(got, "-l")
	require.Equal(t, "0", got[i+1])
	require.NotContains(t, got, "-n")
}
