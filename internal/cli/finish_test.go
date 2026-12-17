package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/gitcli"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func finishEnvelope(t *testing.T, out *bytes.Buffer) Envelope {
	t.Helper()
	var e Envelope
	dec := json.NewDecoder(out)
	if err := dec.Decode(&e); err != nil || e.Schema != "1" {
		t.Fatalf("invalid envelope: %+v %v", e, err)
	}
	if dec.Decode(new(any)) != io.EOF {
		t.Fatal("expected a single JSON object")
	}
	return e
}

func TestFinishCLIArguments(t *testing.T) {
	id := strings.Repeat("a", 32)
	for _, tt := range []struct {
		args []string
		code int
	}{
		{[]string{"finish", "execute", id}, 3},
		{[]string{"finish", "execute", id, "--confirm", strings.Repeat("b", 32)}, 3},
		{[]string{"finish", "execute", id, "--confirm", id, "--dry-run"}, 2},
		{[]string{"finish", "execute", id, "--confirm", id, "--merge-mode", "ff-only"}, 2},
		{[]string{"finish", "preview", "--worktree", ".", "--target", "main", "--merge-mode", "squash"}, 2},
	} {
		var out, diag bytes.Buffer
		code := run(t.Context(), append(tt.args, "--json"), &out, &diag, func() (core.WorktreePort, error) {
			t.Fatal("argument validation reached Git")
			return nil, nil
		})
		e := finishEnvelope(t, &out)
		if code != tt.code || e.Status != "ERROR" || e.Data != nil || len(e.Errors) != 1 {
			t.Fatal(tt.args, code, e)
		}
	}
}

func TestFinishCLIOutcomeEvidence(t *testing.T) {
	id := strings.Repeat("a", 32)
	result := safety.FinishResult{
		Operation: storage.Operation{ID: id, State: "PARTIAL", Reason: "PREVIEW_CHANGED",
			Finish: &storage.FinishEvent{TargetAfter: strings.Repeat("b", 40), MergeOutcome: "FAST_FORWARDED"}},
		Facts: safety.FinishFacts{Mode: "ff-only"},
	}
	for _, tc := range []struct {
		reason, state, command string
		code                   int
	}{
		{"FINISH_PARTIAL", "PARTIAL", "finish.execute", 7},
		{"RESULT_UNCERTAIN", "NEEDS_REVIEW", "finish.execute", 6},
		{"", "PARTIAL", "finish.operation", 0},
	} {
		var out, diag bytes.Buffer
		var err error
		if tc.reason != "" {
			err = &safety.Error{Code: tc.reason}
		}
		code := replyFinish(&out, &diag, true, tc.command, id, result, err)
		e := finishEnvelope(t, &out)
		data, ok := e.Data.(map[string]any)
		if code != tc.code || e.Status != tc.state || e.Command != tc.command || len(e.Errors) != 0 ||
			!ok || data["state"] != "PARTIAL" || data["merge_outcome"] != "FAST_FORWARDED" || data["post_merge_status"] != "VERIFIED" {
			t.Fatal(code, e)
		}
	}
	var out, diag bytes.Buffer
	code := replyFinish(&out, &diag, true, "finish.execute", id, safety.FinishResult{}, &safety.Error{Code: "RESULT_UNCERTAIN"})
	e := finishEnvelope(t, &out)
	if code != 6 || e.Status != "ERROR" || e.Data != nil || len(e.Errors) != 1 {
		t.Fatal(code, e)
	}
	result.Operation.State = "BLOCKED"
	result.Operation.Finish = &storage.FinishEvent{}
	code = replyFinish(&out, &diag, true, "finish.execute", id, result, &safety.Error{Code: "RESULT_UNCERTAIN"})
	e = finishEnvelope(t, &out)
	data := e.Data.(map[string]any)
	if code != 6 || e.Status != "NEEDS_REVIEW" || data["state"] != "BLOCKED" ||
		data["merge_outcome"] != "NOT_EXECUTED" || data["cleanup_outcome"] != "NOT_ATTEMPTED" {
		t.Fatal(code, e)
	}
}

func TestFinishCLIDefaultForkAndOperationKinds(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	source := r.AddLinkedWorktree(t, "source", "")
	r.Run(t, "-C", source, "commit", "--allow-empty", "-m", "source")
	r.CommitEmpty(t, "target")
	beforeSource, beforeTarget := r.OID(t, "source"), r.OID(t, "main")
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(args ...string) (Envelope, int) {
		t.Helper()
		var out, diag bytes.Buffer
		code := run(t.Context(), append(args, "--repo", r.Root, "--json"), &out, &diag, func() (core.WorktreePort, error) { return a, nil })
		return finishEnvelope(t, &out), code
	}
	p, code := invoke("finish", "preview", "--worktree", source, "--target", "main")
	if safety.CheckWritePlatform(source, r.Root) != nil {
		if code != 3 || len(p.Errors) != 1 || p.Errors[0].Code != "PLATFORM_NOT_CERTIFIED" {
			t.Fatal(code, p)
		}
		return
	}
	data, ok := p.Data.(map[string]any)
	if code != 0 || p.Status != "INELIGIBLE" || !storage.ValidateID(p.OperationID) || !ok ||
		data["mode"] != "ff-only" || data["merge_plan"] != "MERGE_COMMIT_REQUIRED" || data["finish_eligible"] != false {
		t.Fatal(code, p)
	}
	id := p.OperationID
	query, code := invoke("operation", id)
	if code != 0 || query.Command != "finish.operation" || query.Status != "INELIGIBLE" {
		t.Fatal(code, query)
	}
	for _, tc := range []struct {
		args   []string
		reason string
		code   int
	}{
		{[]string{"finish", "execute", id, "--confirm", id}, "PREVIEW_CONSUMED", 4},
		{[]string{"cleanup", "execute", id, "--confirm", id}, "OPERATION_KIND_MISMATCH", 3},
		{[]string{"restore", id, "--confirm", id}, "OPERATION_KIND_MISMATCH", 3},
	} {
		e, code := invoke(tc.args...)
		if code != tc.code || len(e.Errors) != 1 || e.Errors[0].Code != tc.reason {
			t.Fatal(tc.args, code, e)
		}
	}
	if r.OID(t, "source") != beforeSource || r.OID(t, "main") != beforeTarget {
		t.Fatal("refusal changed a branch")
	}
}

func TestFinishCLIProtectedLifecycle(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	source := r.AddLinkedWorktree(t, "source", "")
	const name = "finish.txt"
	const content = "protected finish\n"
	if err := os.WriteFile(filepath.Join(source, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	r.Run(t, "-C", source, "add", "--", name)
	r.Run(t, "-C", source, "commit", "-m", "source")
	commit := r.OID(t, "source")
	a, err := gitcli.New(gitcli.Options{ExecutablePath: r.Git, WorkingDirectory: r.Root, Environment: r.Env})
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(wantCode int, wantCommand, wantStatus string, args ...string) Envelope {
		t.Helper()
		var out, diag bytes.Buffer
		code := run(t.Context(), append(args, "--repo", r.Root, "--json"), &out, &diag, func() (core.WorktreePort, error) {
			return a, nil
		})
		e := finishEnvelope(t, &out)
		if code != wantCode || e.Command != wantCommand || e.Status != wantStatus {
			t.Fatalf("args=%v code=%d envelope=%+v diagnostics=%s", args, code, e, diag.String())
		}
		return e
	}
	args := []string{"finish", "preview", "--worktree", source, "--target", "main"}
	if gate := safety.CheckWritePlatform(source, r.Root); gate != nil {
		e := invoke(3, "finish.preview", "ERROR", args...)
		if len(e.Errors) != 1 || e.Errors[0].Code != safety.Code(gate) {
			t.Fatal(e)
		}
		return
	}
	p := invoke(0, "finish.preview", "PREVIEWED", args...)
	if !storage.ValidateID(p.OperationID) {
		t.Fatal(p)
	}
	preview := p.Data.(map[string]any)
	if preview["mode"] != "ff-only" || preview["expected_target_after"] != commit ||
		preview["target_after"] != nil || preview["finish_eligible"] != true {
		t.Fatal(preview)
	}
	finished := invoke(0, "finish.execute", "FINISHED", "finish", "execute", p.OperationID, "--confirm", p.OperationID)
	data := finished.Data.(map[string]any)
	child, ok := data["cleanup_operation_id"].(string)
	if !ok || !storage.ValidateID(child) || child == p.OperationID ||
		data["merge_outcome"] != "FAST_FORWARDED" || data["post_merge_status"] != "VERIFIED" ||
		data["target_after"] != commit || data["cleanup_outcome"] != "REMOVED" {
		t.Fatal(data)
	}
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatalf("source path after finish: %v", err)
	}
	invoke(0, "operation", "REMOVED", "operation", child)
	invoke(0, "restore", "RESTORED", "restore", child, "--confirm", child)
	invoke(0, "operation", "RESTORED", "operation", child)
	q := invoke(0, "finish.operation", "FINISHED", "operation", p.OperationID)
	qData := q.Data.(map[string]any)
	if qData["cleanup_operation_id"] != child || qData["cleanup_outcome"] != "REMOVED" {
		t.Fatal(qData)
	}
	got, err := os.ReadFile(filepath.Join(source, name))
	if err != nil || string(got) != content || r.OID(t, "main") != commit || r.OID(t, "source") != commit {
		t.Fatalf("restored data: %q, %v", got, err)
	}
}
