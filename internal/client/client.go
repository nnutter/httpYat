package client

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

const defaultBin = "httpyac"

// Sender runs a request from an .http file.
type Sender interface {
	Send(ctx context.Context, in Input) (Result, error)
}

// SendFunc adapts a function to Sender.
type SendFunc func(ctx context.Context, in Input) (Result, error)

// Send implements Sender.
func (f SendFunc) Send(ctx context.Context, in Input) (Result, error) {
	return f(ctx, in)
}

// Input selects one httpYac request and optional variable overlays.
type Input struct {
	File    string
	Line    int // 1-based source line of the request
	Name    string
	Vars    map[string]string
	Timeout time.Duration
}

func (in Input) args(timeout time.Duration) []string {
	args := []string{"send", "--json", "--raw", "--output", "response", "--no-color"}
	if timeout > 0 {
		args = append(args, "--timeout", strconv.FormatInt(timeout.Milliseconds(), 10))
	}
	if name := strings.TrimSpace(in.Name); name != "" {
		args = append(args, "-n", name)
	} else if in.Line > 0 {
		// httpyac region lines are 0-based. Pass the value as a string so
		// --line 0 still matches (the CLI treats a numeric 0 as missing).
		args = append(args, "-l", strconv.Itoa(in.Line-1))
	}
	// The file precedes --var: httpyac declares --var as variadic, so it
	// swallows any argument after it, including the file itself.
	args = append(args, in.File)
	for _, name := range slices.Sorted(maps.Keys(in.Vars)) {
		if name == "" {
			continue
		}
		args = append(args, "--var", name+"="+in.Vars[name])
	}
	return args
}

// Options configure the httpyac CLI runner.
type Options struct {
	Bin     string
	Timeout time.Duration
}

type execFunc func(ctx context.Context, bin string, args []string) (stdout, stderr []byte, err error)

// Runner invokes the httpyac CLI.
type Runner struct {
	bin     string
	timeout time.Duration
	exec    execFunc
}

// Send runs one request with httpyac send --json.
func (r *Runner) Send(ctx context.Context, in Input) (Result, error) {
	if r == nil {
		return Result{}, errors.New("httpyac runner is not configured")
	}
	if in.File == "" {
		return Result{}, errors.New("missing .http file path")
	}
	if in.Name == "" && !hasRequestLine(in.Line) {
		return Result{}, errors.New("missing request name or line")
	}

	timeout := in.Timeout
	if timeout <= 0 {
		timeout = r.Timeout()
	}
	args := in.args(timeout)

	runCtx := ctx
	cancel := func() {}
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout+2*time.Second)
	}
	defer cancel()

	stdout, stderr, err := r.exec(runCtx, r.bin, args)
	res, parseErr := parseOutput(stdout)
	if parseErr == nil {
		return res, nil
	}
	if err != nil {
		return Result{}, wrapRunError(r.bin, err, stderr)
	}
	if len(bytes.TrimSpace(stderr)) > 0 {
		return Result{}, fmt.Errorf("httpyac: %s", bytes.TrimSpace(stderr))
	}
	return Result{}, parseErr
}

// Timeout is the default CLI connection timeout.
func (r *Runner) Timeout() time.Duration {
	if r == nil || !hasTimeout(r.timeout) {
		return 30 * time.Second
	}
	return r.timeout
}

func hasRequestLine(line int) bool { return line > 0 }

func hasTimeout(timeout time.Duration) bool { return timeout > 0 }

// New returns a Sender that runs httpyac.
func New(opts Options) *Runner {
	return &Runner{
		bin:     cmp.Or(opts.Bin, defaultBin),
		timeout: opts.Timeout,
		exec:    runCLI,
	}
}

func runCLI(ctx context.Context, bin string, args []string) (stdout, stderr []byte, err error) {
	if _, err := exec.LookPath(bin); err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err = cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

func wrapRunError(bin string, err error, stderr []byte) error {
	if ee, ok := errors.AsType[*exec.Error](err); ok && errors.Is(ee.Err, exec.ErrNotFound) {
		return fmt.Errorf("httpyac CLI not found (%s); install httpyac or pass -httpyac", bin)
	}
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("httpyac CLI not found (%s); install httpyac or pass -httpyac", bin)
	}
	msg := bytes.TrimSpace(stderr)
	if len(msg) > 0 {
		return fmt.Errorf("httpyac: %s", msg)
	}
	return fmt.Errorf("httpyac: %w", err)
}
