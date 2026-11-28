package client

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseOutputResponse(t *testing.T) {
	src := `{
  "_meta": {"version": "1.1.0"},
  "requests": [{
    "name": "listUsers",
    "line": 3,
    "duration": 12,
    "response": {
      "protocol": "HTTP/1.1",
      "statusCode": 201,
      "statusMessage": "Created",
      "headers": {
        "content-type": "application/json",
        "x-trace": ["abc", "def"]
      },
      "body": {"id": 1, "ok": true}
    }
  }]
}`
	res, err := parseOutput([]byte(src))
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, res.StatusCode)
	assert.Contains(t, res.Status, "201")
	assert.Equal(t, "application/json", res.ContentType)
	{
		got := res.Headers.Values("X-Trace")
		assert.Equal(t, "abc,def", strings.Join(got, ","))
	}
	assert.Contains(t, string(res.Body), `"ok"`)
	assert.Equal(t, int64(12), res.Duration.Milliseconds())
}

func TestParseOutputBufferBodyAndPreamble(t *testing.T) {
	src := "log line\n" + `{
  "requests": [{
    "response": {
      "statusCode": 200,
      "body": {"type": "Buffer", "data": [104, 105]}
    }
  }]
}`
	res, err := parseOutput([]byte(src))
	require.NoError(t, err)
	assert.Equal(t, "hi", string(res.Body))
}

func TestParseOutputErrors(t *testing.T) {
	{
		_, err := parseOutput(nil)
		require.Error(t, err)
	}
	{
		_, err := parseOutput([]byte(`{"requests":[]}`))
		require.Error(t, err)
	}
	{
		_, err := parseOutput([]byte(`not-json`))
		require.Error(t, err)
	}
}
