package gitcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func TestProcessHelper(t *testing.T) {
	if os.Getenv("WTG_RUNNER_HELPER") != "1" {
		return
	}
	mode := ""
	for i, a := range os.Args {
		if a == "--" && i+1 < len(os.Args) {
			mode = os.Args[i+1]
			break
		}
	}
	switch mode {
	case "stdin":
		if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
			os.Exit(8)
		}
	case "sleep":
		time.Sleep(10 * time.Second)
	case "flood":
		fmt.Fprint(os.Stdout, strings.Repeat("o", 8192))
		fmt.Fprint(os.Stderr, strings.Repeat("e", 8192))
	case "argv":
		fmt.Fprint(os.Stdout, strings.Join(os.Args[len(os.Args)-3:], "\x00"))
	case "fail":
		os.Exit(7)
	default:
		fmt.Fprint(os.Stdout, "done")
	}
	os.Exit(0)
}
func testInvocation(t *testing.T, mode string) invocation {
	t.Helper()
	return invocation{executable: os.Args[0], directory: t.TempDir(), kind: "test", env: append(os.Environ(), "WTG_RUNNER_HELPER=1"),
		args: []string{"-test.run=^TestProcessHelper$", "--", mode}, timeout: 3 * time.Second, outputLimit: 32768}
}
func assertKind(t *testing.T, err error, kind string) {
	t.Helper()
	var ge *core.GitError
	if !errors.As(err, &ge) || ge.Kind != kind {
		t.Fatalf("got %v want %s", err, kind)
	}
}
func TestProcessBoundaries(t *testing.T) {
	for _, tt := range []struct {
		name, mode, kind string
		limit            int
		timeout          time.Duration
	}{
		{"success", "ok", "", 32768, 3 * time.Second}, {"nonzero", "fail", core.GitExecution, 32768, 3 * time.Second},
		{"timeout", "sleep", core.Timeout, 32768, 100 * time.Millisecond}, {"combined output", "flood", core.OutputLimit, 12000, 3 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := testInvocation(t, tt.mode)
			in.outputLimit, in.timeout = tt.limit, tt.timeout
			start := time.Now()
			result, err := runProcess(context.Background(), in)
			if tt.kind == "" {
				if err != nil || result.ExitCode == nil || *result.ExitCode != 0 {
					t.Fatal(err)
				}
			} else {
				assertKind(t, err, tt.kind)
			}
			if len(result.Stdout)+len(result.Stderr) > tt.limit {
				t.Fatal("combined output exceeded limit")
			}
			if time.Since(start) > 5*time.Second {
				t.Fatal("process was not reaped promptly")
			}
			if tt.mode == "fail" && (result.ExitCode == nil || *result.ExitCode != 7) {
				t.Fatal("real exit status lost")
			}
		})
	}
	t.Run("parent cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		r, err := runProcess(ctx, testInvocation(t, "sleep"))
		assertKind(t, err, core.Canceled)
		if r.ExitCode != nil {
			t.Fatal("invented exit status")
		}
	})
	t.Run("parent deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		_, err := runProcess(ctx, testInvocation(t, "sleep"))
		assertKind(t, err, core.Timeout)
	})
	t.Run("no shell", func(t *testing.T) {
		in := testInvocation(t, "argv")
		want := []string{"space path", "引号\" and \\", "$(not-a-command) & x"}
		in.args = append(in.args, want...)
		r, err := runProcess(context.Background(), in)
		if err != nil {
			t.Fatal(err)
		}
		if string(r.Stdout) != strings.Join(want, "\x00") {
			t.Fatalf("argv altered: %q", r.Stdout)
		}
	})
	t.Run("start failure", func(t *testing.T) {
		in := testInvocation(t, "ok")
		in.executable = in.directory + string(os.PathSeparator) + "missing"
		r, err := runProcess(context.Background(), in)
		assertKind(t, err, core.GitUnavailable)
		if r.Started || r.ExitCode != nil {
			t.Fatal("invented process state")
		}
	})
}
func TestBoundedOutputExactLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := &boundedOutput{limit: 5, cancel: cancel}
	outputStream{owner: b}.Write([]byte("abc"))
	outputStream{owner: b, stderr: true}.Write([]byte("de"))
	if b.exceeded {
		t.Fatal("exact limit rejected")
	}
	outputStream{owner: b}.Write([]byte("f"))
	if !b.exceeded || ctx.Err() == nil || b.stdout.Len()+b.stderr.Len() != 5 {
		t.Fatal("combined budget not enforced")
	}
}
