package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestEnvironmentPolicy(t *testing.T) {
	source := []string{"HOME=/preserved", "GIT_DIR=secret-dir", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=secret-key",
		"GIT_CONFIG_VALUE_0=secret-value", "GIT_FUTURE_UNKNOWN=secret-unknown", "GIT_TRACE=secret-trace"}
	out, diag, err := environment(source, false)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(out, "\n")
	if !strings.Contains(all, "HOME=/preserved") || strings.Contains(all, "secret-") {
		t.Fatal("unsafe environment", all)
	}
	for _, d := range diag {
		if strings.Contains(d.Message, "secret") {
			t.Fatal("secret in diagnostic")
		}
	}
	if source[1] != "GIT_DIR=secret-dir" {
		t.Fatal("parent environment mutated")
	}
	_, _, err = environment(source, true)
	assertKind(t, err, core.EnvironmentPolicy)
	for _, source := range [][]string{
		{"GIT_CONFIG_NOSYSTEM=invalid"}, {"GIT_CONFIG_GLOBAL=relative"},
		{"GIT_CONFIG_GLOBAL="}, {"GIT_CONFIG_SYSTEM=" + t.TempDir()},
	} {
		_, _, err = environment(source, false)
		if err == nil {
			t.Fatal("invalid configuration source accepted")
		}
	}
	for _, strict := range []bool{false, true} {
		out, _, err = environment([]string{"GIT_CONFIG_NOSYSTEM=1", "git_config_nosystem=0"}, strict)
		if runtime.GOOS == "windows" {
			assertKind(t, err, core.EnvironmentPolicy)
		} else {
			if err != nil {
				t.Fatal("case-sensitive environment names treated as duplicates", err)
			}
			all := "\n" + strings.Join(out, "\n") + "\n"
			if !strings.Contains(all, "\nGIT_CONFIG_NOSYSTEM=1\n") || !strings.Contains(all, "\ngit_config_nosystem=0\n") {
				t.Fatal("case-sensitive environment names changed", out)
			}
		}
	}
	out, _, err = environment([]string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1"}, true)
	if err != nil || !strings.Contains(strings.Join(out, "\n"), "GIT_CONFIG_GLOBAL="+os.DevNull) {
		t.Fatal("normal sources lost")
	}
}
func TestExecutablePolicy(t *testing.T) {
	for _, path := range []string{"git", "./git", "helper.cmd", "path\x00bad"} {
		_, err := resolveGit(path, nil)
		assertKind(t, err, core.GitUnavailable)
	}
	_, err := resolveGit("", []string{"PATH=." + string(os.PathListSeparator)})
	assertKind(t, err, core.GitUnavailable)
	_, err = New(Options{ExecutablePath: filepath.Join(t.TempDir(), "missing")})
	assertKind(t, err, core.GitUnavailable)
	name := "git"
	if runtime.GOOS == "windows" {
		name = "git.exe"
	}
	wrapper := filepath.Join(t.TempDir(), name)
	if err = os.WriteFile(wrapper, []byte("#!/bin/sh\nexec /usr/bin/git \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	_, err = resolveGit(wrapper, nil)
	assertKind(t, err, core.GitUnavailable)
}
func TestSinglePathAndEvidence(t *testing.T) {
	for _, value := range []string{"/with space ", "/with\nembedded\n", "/ends-in-cr\r", "C:/空间/with \"quote\""} {
		got, err := singleValue([]byte(value + "\n"))
		if err != nil || got != value {
			t.Fatalf("path changed: %q", got)
		}
	}
	for _, raw := range [][]byte{nil, []byte("unterminated"), []byte{'x', 0, '\n'}} {
		if _, err := singleValue(raw); err == nil {
			t.Fatal("broken output accepted")
		}
	}
	base := t.TempDir()
	p := pathEvidence("absent", base)
	if p.AbsoluteState != "AVAILABLE" || p.ResolveState != "MISSING" || p.Absolute == "" {
		t.Fatal("absolute evidence was lost")
	}
	if runtime.GOOS != "windows" {
		path := filepath.Join(base, "real\nnewline")
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		p = pathEvidence(path, base)
		if p.ResolveState != "RESOLVED" || p.Absolute != path {
			t.Fatal("real newline path changed")
		}
	}
	if runtime.GOOS == "windows" {
		p = pathEvidence(string([]byte{0xff}), base)
		if p.AbsoluteState != "UNSUPPORTED" {
			t.Fatal("lossy Windows path was accepted")
		}
	}
}
func TestDiscoveryCapabilityFailures(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	for _, key := range discoveryFeatures {
		t.Run(key, func(t *testing.T) {
			a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env})
			if err != nil {
				t.Fatal(err)
			}
			original := a.run
			commandKind := key
			if key == "show_object_format" {
				commandKind = "discover_common"
			}
			injected := false
			a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
				if in.kind == commandKind {
					injected = true
					code := 0
					return core.GitCommandResult{Started: true, ExitCode: &code, Stdout: []byte("--unsupported-option\n")}, nil
				}
				return original(ctx, in)
			}
			_, err = a.Discover(context.Background(), r.Root)
			assertKind(t, err, core.UnsupportedCapability)
			if !injected {
				t.Fatal("capability failure injection was not exercised", key)
			}
		})
	}
}
func TestDiscoveryOverallDeadlineAndCancellation(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	a, err := New(Options{ExecutablePath: r.Git, WorkingDirectory: r.Base, Environment: r.Env, DiscoverTimeout: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	a.run = func(ctx context.Context, in invocation) (core.GitCommandResult, error) {
		<-ctx.Done()
		return core.GitCommandResult{}, contextError(ctx.Err())
	}
	_, err = a.Discover(context.Background(), r.Root)
	assertKind(t, err, core.Timeout)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = a.Discover(ctx, r.Root)
	assertKind(t, err, core.Canceled)
}
