package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

func runFinish(ctx context.Context, port core.WorktreePort, out, diag io.Writer, jsonMode bool, command string, paths []string, values map[string]string) int {
	var id string
	if len(paths) != 0 {
		id = paths[0]
	}
	facts, ok := port.(safety.FinishFactsPort)
	if !ok {
		return replyError(out, diag, jsonMode, command, id, &safety.Error{Code: "UNSUPPORTED_CAPABILITY"})
	}
	manager := safety.FinishManager{Facts: facts}
	if command == "finish.preview" {
		result, err := manager.Preview(ctx, values["--repo"], values["--worktree"], values["--target"], values["--merge-mode"])
		return replyFinish(out, diag, jsonMode, command, result.Operation.ID, result, err)
	}
	manager.Merge, _ = port.(safety.FinishMergePort)
	manager.Writes, _ = port.(safety.WritePort)
	result, err := manager.Execute(ctx, values["--repo"], id, values["--confirm"])
	return replyFinish(out, diag, jsonMode, command, id, result, err)
}

func replyFinish(out, diag io.Writer, jsonMode bool, command, id string, result safety.FinishResult, err error) int {
	op := result.Operation
	state := op.State
	if err == nil && state == "CONFLICT" && !confirmedFinishConflict(result) {
		return replyError(out, diag, jsonMode, command, id, &safety.Error{Code: "RESULT_UNCERTAIN"})
	}
	code := 0
	var diagnostics []PublicError
	if err != nil {
		reason := safety.Code(err)
		if reason == "MERGE_CONFLICT" && (command != "finish.execute" || !confirmedFinishConflict(result)) {
			return replyError(out, diag, jsonMode, command, id, &safety.Error{Code: "RESULT_UNCERTAIN"})
		}
		code = exitFor(reason)
		reliable := op.ID != "" && result.Facts.Mode != ""
		switch {
		case code == 7 && reliable && state == "PARTIAL" && op.Finish != nil && op.Finish.TargetAfter != "" && op.Reason != "":
		case code == 8:
		case code == 6 && reliable && (state != "CONFLICT" || confirmedFinishConflict(result)):
			state = "NEEDS_REVIEW"
		default:
			return replyError(out, diag, jsonMode, command, id, err)
		}
		if code != 8 {
			fmt.Fprintln(diag, reason)
			diagnostics = append(diagnostics, PublicError{Code: reason, Message: "Check the recorded merge and cleanup outcomes before attempting another operation."})
		}
	}
	if state == "CONFLICT" {
		const reason = "MERGE_CONFLICT"
		fmt.Fprintln(diag, reason)
		diagnostics = append(diagnostics, PublicError{Code: reason, Message: "Resolve or abort the merge in the Target worktree, then create a new preview."})
	}
	if state == "" {
		state = "INELIGIBLE"
	}
	data := publicFinish(result, state)
	if jsonMode {
		if emitCode := emit(out, Envelope{Command: command, OperationID: id, Status: state, Data: data, Diagnostics: diagnostics}); emitCode != 0 {
			return emitCode
		}
		return code
	}
	raw, marshalErr := json.MarshalIndent(data, "", "  ")
	if marshalErr != nil {
		return 5
	}
	if _, writeErr := fmt.Fprintf(out, "%s: %s\n%s\n", command, state, raw); writeErr != nil {
		return 5
	}
	return code
}

func confirmedFinishConflict(result safety.FinishResult) bool {
	op := result.Operation
	return storage.ValidateID(op.ID) && result.Facts.Mode == "merge-commit" && op.State == "CONFLICT" &&
		op.Reason == "MERGE_CONFLICT" && op.Finish != nil && op.Finish.MergeOutcome == "CONFLICT" &&
		op.Finish.TargetAfter == "" && op.Finish.ChildID == "" && result.ChildID == ""
}

func publicFinish(result safety.FinishResult, status string) map[string]any {
	op, facts := result.Operation, result.Facts
	a := facts.Merge.Analysis
	reasons := append([]string{}, facts.Reasons...)
	if op.Reason != "" && !slices.Contains(reasons, op.Reason) {
		reasons = append(reasons, op.Reason)
	}
	mergeOutcome, cleanupOutcome := "NOT_EXECUTED", "NOT_ATTEMPTED"
	var targetAfter, postMergeStatus, created, updated any
	if op.ID != "" {
		created, updated = op.CreatedAt, op.UpdatedAt
	}
	journalState := op.State
	if journalState == "" {
		journalState = status
	}
	if op.Finish != nil && op.Finish.MergeOutcome != "" {
		mergeOutcome = op.Finish.MergeOutcome
		if op.Finish.TargetAfter != "" {
			targetAfter, postMergeStatus = op.Finish.TargetAfter, core.Verified
		}
	} else if op.State == "MERGING" || op.State == "NEEDS_REVIEW" {
		mergeOutcome = "UNCERTAIN"
	}
	switch {
	case op.State == "FINISHED" || result.ChildState == "REMOVED":
		cleanupOutcome = "REMOVED"
	case status == "NEEDS_REVIEW" && (op.State == "CLEANING" || result.ChildID != ""):
		cleanupOutcome = "UNCERTAIN"
	case op.State == "PARTIAL":
		cleanupOutcome = "BLOCKED"
	case op.State == "CLEANING":
		cleanupOutcome = "UNCERTAIN"
	}
	var targetWorktree any
	if facts.Target.RegisteredPath != "" {
		targetWorktree = publicWorktree(facts.Target)
	}
	return map[string]any{
		"operation_kind": "FINISH", "operation_id": op.ID, "state": journalState, "sequence": op.Sequence,
		"created_at": created, "updated_at": updated, "mode": facts.Mode,
		"source_worktree": publicWorktree(a.SourceWorktree), "target_worktree": targetWorktree,
		"source_branch": nullableString(a.Source.CanonicalRef), "source_commit": nullableString(string(a.Source.Commit)),
		"target_branch": nullableString(a.Target.CanonicalRef), "target_before": nullableString(string(a.Target.Commit)),
		"current_merge_status": facts.Merge.Status, "post_merge_status": postMergeStatus,
		"merge_plan": facts.Plan, "finish_eligible": op.State == "PREVIEWED" && status == "PREVIEWED",
		"cleanup_eligibility_now": "POST_MERGE_RECHECK_REQUIRED", "reason_codes": reasons,
		"expected_target_after": nullableString(string(facts.ExpectedTargetAfter)), "target_after": targetAfter,
		"merge_outcome": mergeOutcome, "cleanup_outcome": cleanupOutcome,
		"cleanup_operation_id": nullableString(result.ChildID), "content_retention": core.NotEvaluated,
		"project_tests": map[string]string{"responsibility": "EXTERNAL", "execution": "NOT_RUN"},
	}
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
