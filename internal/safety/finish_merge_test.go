package safety

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

type finishMergeStub struct {
	calls int
}

func (p *finishMergeStub) FastForwardFinish(context.Context, core.RepositoryIdentity, core.WorktreeRecord, core.CommitID, core.FinishPolicy) (core.GitCommandResult, error) {
	p.calls++
	return core.GitCommandResult{Started: true}, nil
}

func TestFinishMergePreWriteRefusal(t *testing.T) {
	for _, scenario := range []string{"cancelled", "deadline", "lost-lock"} {
		t.Run(scenario, func(t *testing.T) {
			common := t.TempDir()
			repo := core.RepositoryIdentity{
				CommonGitDir:         core.PathEvidence{Absolute: common},
				CommonDirIdentity:    core.DirectoryIdentity{State: "AVAILABLE", Scheme: "fixture", Volume: "1", FileID: "1"},
				CommonRepositoryKind: "NORMAL", ObjectFormat: "sha1",
			}
			facts := FinishFacts{Mode: finishFFOnly, Plan: fastForward}
			facts.Merge.Analysis.Repository = repo
			raw, err := encodeFinishSnapshot(facts)
			if err != nil {
				t.Fatal(err)
			}
			journal := storage.New(common)
			lock, err := journal.AcquireLease()
			if err != nil {
				t.Fatal(err)
			}
			held := true
			t.Cleanup(func() {
				if held {
					if err := lock.Release(); err != nil {
						t.Error(err)
					}
				}
			})
			op, err := journal.CreateFinish(lock, raw, "PREVIEWED")
			if err != nil {
				t.Fatal(err)
			}
			op, err = journal.ConsumeFinish(lock, op)
			if err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			switch scenario {
			case "cancelled":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			case "deadline":
				expired, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer cancel()
				ctx = expired
			case "lost-lock":
				if err := lock.Release(); err != nil {
					t.Fatal(err)
				}
				held = false
			}
			lease := &finishLease{journal: journal, lock: lock, repository: repo}
			writer := &finishMergeStub{}
			out, _, err := mergeFinish(ctx, t.Context(), nil, writer, lease, op, facts)
			if scenario == "lost-lock" {
				if Code(err) != "LOCK_OWNER_CHANGED" {
					t.Fatalf("lock loss: %v", err)
				}
			} else if !errors.Is(err, ctx.Err()) {
				t.Fatalf("context error: got %v, want %v", err, ctx.Err())
			}
			saved, err := journal.ReadFinish(op.ID)
			if err != nil || writer.calls != 0 || saved.Digest != op.Digest || out.State != "EXECUTING" {
				t.Fatalf("merge calls=%d state=%q journal=%q err=%v", writer.calls, out.State, saved.State, err)
			}
		})
	}
}

func TestFinishMergeEvidence(t *testing.T) {
	for _, scenario := range []string{"already-contained", "fast-forward", "false-success"} {
		t.Run(scenario, func(t *testing.T) {
			r, port, source := finishFixture(t)
			if scenario != "already-contained" {
				finishCommit(t, r, source, "finish.txt")
			}
			preview, err := previewFinish(t.Context(), port, r.Root, source, "main", "")
			if gate := CheckWritePlatform(r.Root, source); gate != nil {
				if Code(err) != "PLATFORM_NOT_CERTIFIED" {
					t.Fatalf("platform result %v", err)
				}
				return
			}
			if err != nil || preview.Operation.State != "PREVIEWED" {
				t.Fatalf("preview %s %v", preview.Operation.State, err)
			}
			id := preview.Operation.ID
			op, lease, err := beginFinish(t.Context(), port, r.Root, id, id)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := lease.lock.Release(); err != nil {
					t.Error(err)
				}
			}()
			stub := &finishMergeStub{}
			var writer FinishMergePort = stub
			if scenario == "fast-forward" {
				writer = port.(FinishMergePort)
			}
			out, after, err := mergeFinish(t.Context(), t.Context(), port, writer, lease, op, preview.Facts)
			if scenario == "false-success" {
				if Code(err) != "RESULT_UNCERTAIN" || out.State != "NEEDS_REVIEW" || stub.calls != 1 || r.OID(t, "main") == r.OID(t, "source") {
					t.Fatalf("fake success state=%q calls=%d err=%v", out.State, stub.calls, err)
				}
				return
			}
			if err != nil || out.State != "MERGED" || out.Finish.TargetAfter != r.OID(t, "main") || stub.calls != 0 ||
				after.Merge.Status != core.Verified || after.Merge.ContentRetention != core.NotEvaluated {
				t.Fatalf("merge state=%q event=%+v err=%v", out.State, out.Finish, err)
			}
			if scenario == "already-contained" && out.Finish.MergeOutcome != "ALREADY_CONTAINED" {
				t.Fatal(out.Finish)
			}
			if scenario == "fast-forward" && out.Finish.MergeOutcome != "FAST_FORWARDED" {
				t.Fatal(out.Finish)
			}
			if !filepath.IsAbs(after.Target.Path.Absolute) || r.OID(t, "main") != r.OID(t, "source") {
				t.Fatal("postcondition failed")
			}
		})
	}
}
