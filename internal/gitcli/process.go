package gitcli

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

type invocation struct {
	executable, directory, kind string
	args, env                   []string
	input                       []byte
	timeout                     time.Duration
	outputLimit                 int
}
type runner func(context.Context, invocation) (core.GitCommandResult, error)

type boundedOutput struct {
	mu             sync.Mutex
	stdout, stderr bytes.Buffer
	limit, used    int
	exceeded       bool
	cancel         context.CancelFunc
}
type outputStream struct {
	owner  *boundedOutput
	stderr bool
}

func (w outputStream) Write(p []byte) (int, error) {
	b := w.owner
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	room := b.limit - b.used
	if room < len(p) {
		p = p[:room]
		b.exceeded = true
		b.cancel()
	}
	if w.stderr {
		b.stderr.Write(p)
	} else {
		b.stdout.Write(p)
	}
	b.used += len(p)
	return n, nil
}

func runProcess(parent context.Context, in invocation) (core.GitCommandResult, error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, in.timeout)
	defer cancel()
	output := &boundedOutput{limit: in.outputLimit, cancel: cancel}
	cmd := exec.CommandContext(ctx, in.executable, in.args...)
	cmd.Dir, cmd.Env = in.directory, in.env
	cmd.Stdin = nil
	if len(in.input) != 0 {
		cmd.Stdin = bytes.NewReader(in.input)
	}
	cmd.Stdout = outputStream{owner: output}
	cmd.Stderr = outputStream{owner: output, stderr: true}
	// Bound waiting on pipes even if an unexpected descendant inherits them.
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	result := core.GitCommandResult{
		CommandKind: in.kind, Started: cmd.Process != nil,
		Stdout: output.stdout.Bytes(), Stderr: output.stderr.Bytes(),
		OutputLimit: output.exceeded, Duration: time.Since(start),
	}
	if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() >= 0 {
		code := cmd.ProcessState.ExitCode()
		result.ExitCode = &code
	}
	kind := core.GitExecution
	switch {
	case output.exceeded:
		kind = core.OutputLimit
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		result.TimedOut = true
		kind = core.Timeout
	case errors.Is(ctx.Err(), context.Canceled):
		result.Canceled = true
		kind = core.Canceled
	case !result.Started:
		kind = core.GitUnavailable
	}
	if err != nil || output.exceeded || ctx.Err() != nil {
		return result, &core.GitError{Kind: kind, Stage: in.kind, Message: "Git process did not complete successfully", Result: &result, Cause: err}
	}
	return result, nil
}
