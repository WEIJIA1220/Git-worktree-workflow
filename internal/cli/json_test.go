package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestJSONEnvelopeAndPrivacy(t *testing.T) {
	var out, diag bytes.Buffer
	secret := "PRIVATE-BLOB-AND-ENVIRONMENT"
	err := &core.GitError{Kind: core.ObjectUnavailable, Message: secret, Result: &core.GitCommandResult{Stdout: []byte(secret), Stderr: []byte(secret)}}
	code := replyError(&out, &diag, true, "verify", "", err)
	if code != 5 || strings.Contains(out.String()+diag.String(), secret) {
		t.Fatal(code, out.String(), diag.String())
	}
	var envelope Envelope
	dec := json.NewDecoder(&out)
	if err := dec.Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Schema != "1" || len(envelope.Errors) != 1 || envelope.Errors[0].Code != core.ObjectUnavailable || envelope.Data != nil {
		t.Fatal(envelope)
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		t.Fatal("more than one JSON object")
	}
	out.Reset()
	if emit(&out, Envelope{Command: "list", Data: map[string]string{"path": string([]byte{255})}}) != 5 {
		t.Fatal("invalid UTF-8 silently replaced")
	}
	out.Reset()
	if emit(&out, Envelope{Command: string([]byte{255}), Status: "OK", Data: map[string]string{}}) != 5 || bytes.Contains(out.Bytes(), []byte(`\ufffd`)) {
		t.Fatal("invalid command encoding silently replaced", out.String())
	}
}

func TestJSONReadOnlyAndPreviewRoundTrip(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	path := r.AddLinkedWorktree(t, "feature", "linked")
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	factory := func() (core.WorktreePort, error) { return a, nil }
	var opID string
	commands := [][]string{
		{"list", "--repo", r.Root, "--json"},
		{"inspect", path, "--repo", r.Root, "--json"},
		{"verify", "--worktree", path, "--target", "main", "--repo", r.Root, "--json"},
		{"cleanup", "preview", "--worktree", path, "--target", "main", "--repo", r.Root, "--json"},
	}
	for _, args := range commands {
		var out, diag bytes.Buffer
		code := run(context.Background(), args, &out, &diag, factory)
		if args[0] == "cleanup" && safety.CheckWritePlatform(path, r.Root) != nil {
			var refused Envelope
			if err := json.Unmarshal(out.Bytes(), &refused); err != nil || code != 3 || refused.Schema != "1" || refused.Data != nil || len(refused.Errors) != 1 || refused.Errors[0].Code != "PLATFORM_NOT_CERTIFIED" {
				t.Fatal("uncertified preview response", code, out.String(), err)
			}
			return
		}
		if code != 0 || diag.Len() != 0 {
			t.Fatal(args, code, out.String(), diag.String())
		}
		var e Envelope
		if err := json.Unmarshal(out.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		if e.Schema != "1" || len(e.Errors) != 0 || e.Data == nil {
			t.Fatal(e)
		}
		if args[0] == "cleanup" {
			if e.Status != "PREVIEWED" || len(e.OperationID) != 32 {
				t.Fatal(e)
			}
			opID = e.OperationID
		}
	}
	var out, diag bytes.Buffer
	if code := run(context.Background(), []string{"operation", opID, "--repo", r.Root, "--json"}, &out, &diag, factory); code != 0 {
		t.Fatal(code, out.String(), diag.String())
	}
	if !strings.Contains(out.String(), `"eligible":true`) {
		t.Fatal(out.String())
	}
	if string(r.Run(t, "rev-parse", "feature")) != string(r.Run(t, "rev-parse", "main")) {
		t.Fatal("preview changed branch")
	}
}

func TestJSONArgumentValidationNeverCallsPort(t *testing.T) {
	for _, args := range [][]string{{"verify", "--json"}, {"cleanup", "preview", "--json"}, {"operation", "../x", "--repo", "", "--json"}, {"list", "--json", "--json"}} {
		var out, diag bytes.Buffer
		called := false
		code := run(context.Background(), args, &out, &diag, func() (core.WorktreePort, error) { called = true; return nil, nil })
		if code != 2 || called || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "INVALID_ARGUMENT") {
			t.Fatal(args, code, called, out.String())
		}
	}
}

func TestJSONFlagBoundary(t *testing.T) {
	for _, args := range [][]string{{"inspect", "--", "--json"}, {"inspect", "--repo", "--json", "path"}} {
		if jsonRequested(args) {
			t.Fatal("option value changed output mode", args)
		}
	}
	if !jsonRequested([]string{"list", "--json"}) {
		t.Fatal("missing JSON flag")
	}
	for _, args := range [][]string{{"inspect"}, {"verify"}, {"list", "--unknown"}} {
		var out, diag bytes.Buffer
		if code := run(context.Background(), args, &out, &diag, func() (core.WorktreePort, error) { t.Fatal("invalid arguments reached port"); return nil, nil }); code != 2 {
			t.Fatal(args, code)
		}
	}
}
