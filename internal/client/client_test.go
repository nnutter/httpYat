package client

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunnerSendUsesCLI(t *testing.T) {
	var gotBin string
	var gotArgs []string
	r := New(Options{Bin: "httpyac-bin", Timeout: time.Second})
	r.exec = func(_ context.Context, bin string, args []string) ([]byte, []byte, error) {
		gotBin = bin
		gotArgs = append([]string(nil), args...)
		return []byte(`{"requests":[{"duration":5,"response":{"statusCode":200,"statusMessage":"OK","body":"{\"ok\":true}"}}]}`), nil, nil
	}

	res, err := r.Send(t.Context(), Input{
		File: "/tmp/api.http",
		Line: 4,
		Vars: map[string]string{"id": "7"},
	})
	require.NoError(t, err)
	assert.Equal(t, "httpyac-bin", gotBin)
	assert.True(t, containsPair(gotArgs, "-l", "3"))
	assert.True(t, containsPair(gotArgs, "--var", "id=7"))
	assert.Equal(t, 200, res.StatusCode)
}

func TestRunnerSendPrefersJSONOnNonZeroExit(t *testing.T) {
	r := New(Options{})
	r.exec = func(context.Context, string, []string) ([]byte, []byte, error) {
		return []byte(`{"requests":[{"response":{"statusCode":418,"statusMessage":"I'm a teapot"}}]}`), []byte("failed tests"), errors.New("exit 1")
	}
	res, err := r.Send(t.Context(), Input{File: "a.http", Name: "x"})
	require.NoError(t, err)
	assert.Equal(t, 418, res.StatusCode)
}

func TestRunnerSendMissingBinary(t *testing.T) {
	r := New(Options{Bin: "httpyac-missing"})
	r.exec = func(context.Context, string, []string) ([]byte, []byte, error) {
		return nil, nil, &exec.Error{Name: "httpyac-missing", Err: exec.ErrNotFound}
	}
	_, err := r.Send(t.Context(), Input{File: "a.http", Line: 1})
	require.ErrorContains(t, err, "not found")
}

func TestRunnerSendRequiresFile(t *testing.T) {
	_, err := New(Options{}).Send(t.Context(), Input{Line: 1})
	require.Error(t, err)
}

func TestWrapRunErrorUsesStderr(t *testing.T) {
	err := wrapRunError("httpyac", errors.New("exit 2"), []byte(" cannot find file \n"))
	require.Contains(t, err.Error(), "cannot find file")
}

func containsPair(args []string, flag, value string) bool {
	for i := 0; i < len(args)-1; i++ {
		if args[i] != flag {
			continue
		}
		if args[i+1] == value {
			return true
		}
	}
	return false
}

func TestDefaultBin(t *testing.T) {
	r := New(Options{})
	require.Equal(t, "httpyac", r.bin)
	require.Equal(t, 30*time.Second, r.Timeout())
}
