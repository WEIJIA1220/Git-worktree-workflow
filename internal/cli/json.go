package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/safety"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

type PublicError struct {
	Code    string `json:"reason_code"`
	Message string `json:"message"`
}
type Envelope struct {
	Schema      string        `json:"schema_version"`
	Command     string        `json:"command"`
	OperationID string        `json:"operation_id"`
	Status      string        `json:"status"`
	Data        any           `json:"data"`
	Errors      []PublicError `json:"errors"`
	Diagnostics []PublicError `json:"diagnostics"`
}

func validStrings(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if !v.IsNil() {
			return validStrings(v.Elem())
		}
	case reflect.String:
		return utf8.ValidString(v.String())
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if !validStrings(v.Field(i)) {
				return false
			}
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if !validStrings(v.Index(i)) {
				return false
			}
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			if !validStrings(k) || !validStrings(v.MapIndex(k)) {
				return false
			}
		}
	}
	return true
}
func emit(out io.Writer, e Envelope) int {
	e.Schema = "1"
	if e.Errors == nil {
		e.Errors = []PublicError{}
	}
	if e.Diagnostics == nil {
		e.Diagnostics = []PublicError{}
	}
	if !validStrings(reflect.ValueOf(e)) {
		e.Status = "ERROR"
		e.Data = nil
		if !utf8.ValidString(e.Command) {
			e.Command = "unknown"
		}
		if !utf8.ValidString(e.OperationID) {
			e.OperationID = ""
		}
		e.Diagnostics = []PublicError{}
		e.Errors = []PublicError{{Code: "UNSUPPORTED_PATH_ENCODING", Message: "Result contains unsupported UTF-8 encoding."}}
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return 5
	}
	raw = append(raw, '\n')
	if n, err := out.Write(raw); err != nil || n != len(raw) {
		return 5
	}
	if len(e.Errors) > 0 {
		return exitFor(e.Errors[0].Code)
	}
	return 0
}
func exitFor(code string) int {
	switch code {
	case "INVALID_ARGUMENT", "INVALID_OPERATION_ID":
		return 2
	case "CANCELED", "CANCELLED":
		return 130
	case "PREVIEW_CHANGED", "PREVIEW_EXPIRED", "PREVIEW_CONSUMED", "STATE_CHANGED":
		return 4
	case "RESULT_UNCERTAIN":
		return 6
	case "FINISH_PARTIAL":
		return 7
	case "MERGE_CONFLICT":
		return 8
	case "MERGE_IN_PROGRESS":
		return 3
	case "NOT_AUTHORIZED", "PLATFORM_NOT_CERTIFIED", "GUARDIAN_LOCKED", "SAFETY_REFUSED", "PROTECTED_PATH", "BRANCH_CONFLICT", "BRANCH_REBUILD_AUTHORIZATION_REQUIRED", "PATH_OCCUPIED", "BRANCH_CHECKED_OUT", "BACKUP_REF_INVALID", "RESTORE_STATE_REFUSED", "RESTORE_PARENT_CHANGED", "RESTORE_CHECKOUT_UNSUPPORTED", "REPOSITORY_MISMATCH", "OPERATION_KIND_MISMATCH", "OPERATION_ID_AMBIGUOUS", "MERGE_MODE_UNSUPPORTED", "TARGET_WORKTREE_PRUNABLE", "TARGET_PATH_UNAVAILABLE", "TARGET_REGISTRATION_INCOMPLETE":
		return 3
	}
	return 5
}
func replyError(out, diag io.Writer, jsonMode bool, command, id string, err error) int {
	code := safety.Code(err)
	fmt.Fprintln(diag, display(code))
	if jsonMode {
		return emit(out, Envelope{Command: command, OperationID: id, Status: "ERROR", Errors: []PublicError{{Code: code, Message: "Operation failed or was refused; no success is claimed."}}})
	}
	return exitFor(code)
}
func argumentError() error { return &safety.Error{Code: "INVALID_ARGUMENT"} }

func newCommand(args []string) bool {
	if len(args) > 0 && (args[0] == "finish" || args[0] == "cleanup" || args[0] == "operation" || args[0] == "restore") {
		return true
	}
	return jsonRequested(args)
}

func jsonRequested(args []string) bool {
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			break
		}
		if args[i] == "--json" {
			return true
		}
		switch args[i] {
		case "--repo", "--worktree", "--target", "--target-commit", "--confirm", "--merge-mode":
			i++
		}
	}
	return false
}

func runStructured(ctx context.Context, args []string, out, diag io.Writer, factory func() (core.WorktreePort, error)) int {
	command := ""
	if len(args) > 0 {
		command = args[0]
	}
	jsonMode := jsonRequested(args)
	bad := func() int { return replyError(out, diag, jsonMode, command, "", argumentError()) }
	if command != "list" && command != "inspect" && command != "verify" && command != "cleanup" && command != "operation" && command != "restore" && command != "finish" {
		return bad()
	}
	start := 1
	if command == "cleanup" || command == "finish" {
		if len(args) < 2 || (args[1] != "preview" && args[1] != "execute") {
			return bad()
		}
		command += "." + args[1]
		start = 2
	}
	acceptsID := command == "operation" || command == "cleanup.execute" || command == "restore" || command == "finish.execute"
	acceptsConfirm := acceptsID && command != "operation"
	preview := command == "cleanup.preview" || command == "finish.preview"
	values := map[string]string{"--repo": "."}
	seen := map[string]bool{}
	var paths []string
	for i := start; i < len(args); i++ {
		arg := args[i]
		if arg == "--rebuild-branch" && command == "restore" {
			if seen[arg] {
				return bad()
			}
			seen[arg] = true
			continue
		}
		if arg == "--json" {
			if seen[arg] {
				return bad()
			}
			seen[arg] = true
			continue
		}
		if arg == "--dry-run" && command == "cleanup.execute" {
			if seen[arg] {
				return bad()
			}
			seen[arg] = true
			continue
		}
		if arg == "--" {
			paths = append(paths, args[i+1:]...)
			break
		}
		key, value, inline := strings.Cut(arg, "=")
		if !strings.HasPrefix(key, "-") {
			paths = append(paths, arg)
			continue
		}
		allowed := key == "--repo" || acceptsConfirm && key == "--confirm" ||
			preview && (key == "--worktree" || key == "--target") ||
			command == "finish.preview" && key == "--merge-mode" ||
			command == "verify" && (key == "--worktree" || key == "--target" || key == "--target-commit")
		if !allowed || seen[key] {
			return bad()
		}
		seen[key] = true
		if !inline {
			i++
			if i == len(args) {
				return bad()
			}
			value = args[i]
		}
		if value == "" || strings.IndexByte(value, 0) >= 0 || !utf8.ValidString(value) {
			return bad()
		}
		values[key] = value
	}
	if command == "list" && len(paths) != 0 || command == "inspect" && len(paths) != 1 || acceptsID && len(paths) != 1 {
		return bad()
	}
	if command == "verify" && (!seen["--worktree"] || seen["--target"] == seen["--target-commit"] || len(paths) != 0) {
		return bad()
	}
	if preview && (!seen["--worktree"] || !seen["--target"] || len(paths) != 0) {
		return bad()
	}
	for _, path := range paths {
		if path == "" || strings.IndexByte(path, 0) >= 0 || !utf8.ValidString(path) {
			return bad()
		}
	}
	if acceptsID && !storage.ValidateID(paths[0]) {
		return bad()
	}
	if command == "finish.execute" && !seen["--confirm"] {
		return replyError(out, diag, jsonMode, command, paths[0], &safety.Error{Code: "NOT_AUTHORIZED"})
	}
	if mode := values["--merge-mode"]; mode != "" && mode != "ff-only" && mode != "merge-commit" {
		return bad()
	}
	if seen["--confirm"] && values["--confirm"] != paths[0] {
		return replyError(out, diag, jsonMode, command, paths[0], &safety.Error{Code: "NOT_AUTHORIZED"})
	}
	port, err := factory()
	if err != nil {
		return replyError(out, diag, jsonMode, command, "", err)
	}
	var data any
	id := ""
	status := "OK"
	publicDiagnostics := []PublicError{}
	wm := core.NewWorktreeManager(port)
	switch command {
	case "finish.preview", "finish.execute":
		return runFinish(ctx, port, out, diag, jsonMode, command, paths, values)
	case "list", "inspect":
		var result core.WorktreeList
		if command == "list" {
			result, err = wm.List(ctx, values["--repo"])
		} else {
			result, err = wm.Inspect(ctx, values["--repo"], paths[0])
		}
		if err == nil {
			for _, d := range result.Diagnostics {
				publicDiagnostics = append(publicDiagnostics, PublicError{Code: d.Kind, Message: d.Message})
			}
			trees := make([]any, 0, len(result.Records))
			for _, w := range result.Records {
				trees = append(trees, publicWorktree(w))
			}
			data = map[string]any{"common_git_dir": result.Repository.CommonGitDir.Absolute, "object_format": result.Repository.ObjectFormat, "worktrees": trees, "file_state": "NOT_SCANNED", "cleanup_eligibility": "NOT_EVALUATED"}
		}
	case "verify":
		bp, ok := port.(interface {
			core.BranchPort
			core.MergePort
		})
		if !ok {
			err = &safety.Error{Code: "UNSUPPORTED_CAPABILITY"}
			break
		}
		target := core.RefInput{Kind: core.LocalBranch, Value: values["--target"]}
		if seen["--target-commit"] {
			target = core.RefInput{Kind: core.FullCommit, Value: values["--target-commit"]}
		}
		result, verifyErr := core.NewMergeVerifier(core.NewBranchAnalyzer(wm, bp), bp).Verify(ctx, values["--repo"], values["--worktree"], target)
		err = verifyErr
		if err == nil {
			status = result.Status
			data = map[string]any{"source_commit": result.Analysis.Source.Commit, "target_commit": result.Analysis.Target.Commit, "merge_status": result.Status, "evidence": result.Evidence, "content_retention": result.ContentRetention, "cleanup_eligibility": "NOT_EVALUATED"}
		}
	case "cleanup.preview":
		full, ok := port.(safety.Port)
		if !ok {
			err = &safety.Error{Code: "UNSUPPORTED_CAPABILITY"}
			break
		}
		preview, previewErr := safety.New(full).Preview(ctx, values["--repo"], values["--worktree"], values["--target"])
		err = previewErr
		if err == nil {
			id = preview.Operation.ID
			status = preview.Operation.State
			data, err = publicOperation(preview.Operation)
		}
	case "cleanup.execute":
		id = paths[0]
		full, ok := port.(safety.Port)
		if !ok {
			err = &safety.Error{Code: "UNSUPPORTED_CAPABILITY"}
			break
		}
		writes, ok := port.(safety.WritePort)
		if !ok {
			err = &safety.Error{Code: "UNSUPPORTED_CAPABILITY"}
			break
		}
		manager := &safety.CleanupManager{Engine: safety.New(full), Writes: writes}
		op, executeErr := manager.Execute(ctx, values["--repo"], id, safety.ExecuteOptions{Confirm: seen["--confirm"], DryRun: seen["--dry-run"]})
		err = executeErr
		if err == nil {
			status = op.State
			if seen["--dry-run"] {
				status = "DRY_RUN"
			}
			data, err = publicOperation(op)
		}
	case "restore":
		id = paths[0]
		full, ok := port.(safety.Port)
		if !ok {
			err = &safety.Error{Code: "UNSUPPORTED_CAPABILITY"}
			break
		}
		writes, ok := port.(safety.RecoveryPort)
		if !ok {
			err = &safety.Error{Code: "UNSUPPORTED_CAPABILITY"}
			break
		}
		manager := &safety.RecoveryManager{Engine: safety.New(full), Writes: writes}
		op, restoreErr := manager.Restore(ctx, values["--repo"], id, safety.RestoreOptions{Confirm: seen["--confirm"], RebuildBranch: seen["--rebuild-branch"]})
		err = restoreErr
		if err == nil {
			status = op.State
			data, err = publicOperation(op)
		}
	case "operation":
		discovery, discoverErr := port.Discover(ctx, values["--repo"])
		err = discoverErr
		if err == nil {
			var op storage.Operation
			op, err = storage.New(discovery.Repository.CommonGitDir.Absolute).Read(paths[0])
			if safety.Code(err) == "OPERATION_KIND_MISMATCH" {
				result, readErr := safety.ReadFinish(discovery.Repository, paths[0])
				return replyFinish(out, diag, jsonMode, "finish.operation", paths[0], result, readErr)
			}
			if err == nil {
				s, decodeErr := safety.Decode(op)
				if decodeErr != nil {
					err = decodeErr
					break
				}
				if core.SameRepository(discovery.Repository, s.Repository) != core.IdentityMatchMatch {
					err = &safety.Error{Code: "REPOSITORY_MISMATCH"}
					break
				}
				id = op.ID
				status = op.State
				data, err = publicOperation(op)
			}
		}
	}
	if err != nil {
		return replyError(out, diag, jsonMode, command, id, err)
	}
	envelope := Envelope{Command: command, OperationID: id, Status: status, Data: data, Diagnostics: publicDiagnostics}
	if jsonMode {
		return emit(out, envelope)
	}
	fmt.Fprintf(out, "%s: %s\n", command, status)
	if id != "" {
		fmt.Fprintln(out, "Operation ID:", id)
	}
	raw, marshalErr := json.MarshalIndent(data, "", "  ")
	if marshalErr != nil {
		return 5
	}
	fmt.Fprintln(out, string(raw))
	return 0
}
func publicWorktree(w core.WorktreeRecord) map[string]any {
	diagnostics := make([]PublicError, 0, len(w.Diagnostics))
	for _, d := range w.Diagnostics {
		diagnostics = append(diagnostics, PublicError{Code: d.Kind, Message: d.Message})
	}
	return map[string]any{"path": w.Path.Absolute, "branch": w.Head.BranchRef, "head_commit": w.Head.Commit, "registration": w.Registration, "metadata_state": w.MetadataState, "is_main": w.IsMain, "is_linked": w.IsLinked, "locked": w.Locked, "prunable": w.Prunable, "diagnostics": diagnostics}
}
func publicOperation(op storage.Operation) (any, error) {
	s, err := safety.Decode(op)
	if err != nil {
		return nil, err
	}
	return map[string]any{"operation_id": op.ID, "state": op.State, "sequence": op.Sequence, "created_at": op.CreatedAt, "updated_at": op.UpdatedAt, "backup_ref": op.BackupRef, "reason_code": op.Reason, "eligible": op.State == "PREVIEWED" && len(s.Reasons) == 0, "reason_codes": s.Reasons, "worktree": publicWorktree(s.Worktree), "source_branch": s.Source.CanonicalRef, "source_commit": s.Source.Commit, "target_branch": s.Target.CanonicalRef, "target_commit": s.Target.Commit, "merge_status": s.MergeStatus, "content_retention": s.ContentRetention, "policy": s.Policy, "files": map[string]any{"staged": s.Files.Staged, "content_mismatch": s.Files.ContentMismatch, "untracked": s.Files.Untracked, "ignored": s.Files.Ignored, "hidden_index": s.Files.HiddenIndex, "submodules": s.Files.Submodules, "active_operations": s.Files.ActiveOperations, "unsupported": s.Files.Unsupported}}, nil
}
