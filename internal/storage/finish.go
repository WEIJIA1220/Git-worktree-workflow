package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

const FinishKind = "FINISH"
const FinishSchema = "1"

type FinishEvent struct {
	TargetAfter  string `json:"target_after"`
	MergeOutcome string `json:"merge_outcome"`
	ChildID      string `json:"child_id,omitempty"`
	ChildDigest  string `json:"child_digest,omitempty"`
}

func (j *Journal) CreateFinish(lease *Lease, snapshot json.RawMessage, state string) (Operation, error) {
	if !validFinishStart(state) || !json.Valid(snapshot) || !bytes.HasPrefix(bytes.TrimSpace(snapshot), []byte("{")) {
		return Operation{}, failure("JOURNAL_INVALID")
	}
	unlock, err := lease.hold(j)
	if err != nil {
		return Operation{}, err
	}
	defer unlock()
	return j.create(finishOperations, snapshot, state, lease)
}

func (j *Journal) ReadFinish(id string) (Operation, error) {
	return j.read(finishOperations, id)
}

func (j *Journal) ConsumeFinish(lease *Lease, previous Operation) (Operation, error) {
	return j.advanceFinish(lease, previous, "EXECUTING", "")
}

func (j *Journal) InvalidateFinish(lease *Lease, previous Operation, reason string) (Operation, error) {
	if reason == "" {
		return Operation{}, failure("JOURNAL_INVALID")
	}
	return j.advanceFinish(lease, previous, "INVALIDATED", reason)
}

func (j *Journal) advanceFinish(lease *Lease, previous Operation, state, reason string) (Operation, error) {
	return j.recordFinish(lease, previous, state, nil, reason)
}

func (j *Journal) RecordFinish(lease *Lease, previous Operation, state string, event FinishEvent, reason string) (Operation, error) {
	return j.recordFinish(lease, previous, state, &event, reason)
}

func (j *Journal) recordFinish(lease *Lease, previous Operation, state string, event *FinishEvent, reason string) (Operation, error) {
	unlock, err := lease.hold(j)
	if err != nil {
		return Operation{}, err
	}
	defer unlock()
	current, err := j.ReadFinish(previous.ID)
	if err != nil {
		return Operation{}, err
	}
	if event == nil && current.State != "PREVIEWED" {
		return Operation{}, failure("PREVIEW_CONSUMED")
	}
	if current.Kind != previous.Kind || current.Digest != previous.Digest || current.Sequence != previous.Sequence {
		return Operation{}, failure("JOURNAL_CHANGED")
	}
	next := nextOperation(current, state, "", reason)
	next.Finish = event
	if !validGeneration(finishOperations, next, current) {
		return Operation{}, failure("JOURNAL_INVALID")
	}
	return j.write(finishOperations, next, lease)
}

func validFinishStart(state string) bool {
	return state == "PREVIEWED" || state == "INELIGIBLE"
}

func validGeneration(namespace journalNamespace, current, previous Operation) bool {
	if namespace == cleanupOperations {
		return current.Schema == Schema && current.Kind == "" && current.State != ""
	}
	if current.Schema != FinishSchema || current.Kind != FinishKind || current.BackupRef != "" ||
		!bytes.HasPrefix(bytes.TrimSpace(current.Snapshot), []byte("{")) {
		return false
	}
	if current.Sequence == 0 {
		return validFinishStart(current.State) && current.Reason == "" && current.Finish == nil
	}
	if previous.State == "PREVIEWED" {
		return current.Finish == nil &&
			(current.State == "EXECUTING" && current.Reason == "" || current.State == "INVALIDATED" && current.Reason != "")
	}
	if current.Finish == nil {
		return false
	}
	e := *current.Finish
	switch current.State {
	case "MERGING":
		return previous.State == "EXECUTING" && e == (FinishEvent{}) && current.Reason == ""
	case "MERGED":
		return e.TargetAfter != "" && e.ChildID == "" && e.ChildDigest == "" && current.Reason == "" &&
			(previous.State == "EXECUTING" && e.MergeOutcome == "ALREADY_CONTAINED" || previous.State == "MERGING" && (e.MergeOutcome == "FAST_FORWARDED" || e.MergeOutcome == "MERGE_COMMIT_CREATED"))
	case "CONFLICT":
		return previous.State == "MERGING" && e == (FinishEvent{MergeOutcome: "CONFLICT"}) && current.Reason == "MERGE_CONFLICT"
	case "BLOCKED":
		return (previous.State == "EXECUTING" || previous.State == "MERGING") && e == (FinishEvent{}) && current.Reason != ""
	case "CLEANUP_LINKED":
		if previous.State != "MERGED" || current.Reason != "" || !ValidateID(e.ChildID) || !validDigest(e.ChildDigest) {
			return false
		}
		e.ChildID, e.ChildDigest = "", ""
		return e == *previous.Finish
	case "CLEANING":
		return previous.State == "CLEANUP_LINKED" && e == *previous.Finish && current.Reason == ""
	case "FINISHED":
		return previous.State == "CLEANING" && e == *previous.Finish && current.Reason == ""
	case "PARTIAL":
		return (previous.State == "MERGED" || previous.State == "CLEANUP_LINKED" || previous.State == "CLEANING") && e == *previous.Finish && current.Reason != ""
	case "NEEDS_REVIEW":
		return current.Reason != "" && (previous.State == "MERGING" && e == (FinishEvent{}) ||
			previous.State == "CLEANING" && e == *previous.Finish)
	}
	return false
}

func validDigest(value string) bool {
	return len(value) == 64 && ValidateID(value[:32]) && ValidateID(value[32:])
}

// VisitPendingFinishMerges verifies the journal chains that can still have a
// live merge in progress. Historical confirmed conflicts remain immutable.
func (j *Journal) VisitPendingFinishMerges(ctx context.Context, lease *Lease, visit func(Operation) error) error {
	if err := lease.Check(j); err != nil {
		return err
	}
	path := filepath.Join(j.root, string(finishOperations))
	if err := localfs.CheckAncestors(path); err != nil {
		return failure("STORAGE_PATH")
	}
	dir, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return failure("STORAGE_READ")
	}
	defer dir.Close()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, readErr := dir.ReadDir(32)
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !entry.IsDir() || !ValidateID(entry.Name()) {
				return failure("JOURNAL_CORRUPT")
			}
			op, err := j.ReadFinish(entry.Name())
			if err != nil {
				return err
			}
			switch op.State {
			case "MERGING", "CONFLICT":
			case "NEEDS_REVIEW":
				if op.Finish == nil || op.Finish.MergeOutcome != "" {
					continue
				}
			default:
				continue
			}
			if err := visit(op); err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			return lease.Check(j)
		}
		if readErr != nil {
			return failure("STORAGE_READ")
		}
	}
}

// HasFinishHistory checks for existing finish records without creating metadata.
func (j *Journal) HasFinishHistory() (bool, error) {
	path := filepath.Join(j.root, string(finishOperations))
	if err := localfs.CheckAncestors(path); err != nil {
		return false, failure("STORAGE_PATH")
	}
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil || !fi.IsDir() {
		return false, failure("STORAGE_READ")
	}
	return true, nil
}
