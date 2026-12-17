package core

import "time"

// These categories are internal, not stable public reason codes.
const (
	InvalidArgument       = "INVALID_ARGUMENT"
	PathUnavailable       = "PATH_UNAVAILABLE"
	NotRepository         = "NOT_REPOSITORY"
	UnsupportedBare       = "UNSUPPORTED_BARE"
	UnsupportedLayout     = "UNSUPPORTED_REPOSITORY_LAYOUT"
	GitUnavailable        = "GIT_UNAVAILABLE"
	UnsupportedCapability = "UNSUPPORTED_CAPABILITY"
	GitExecution          = "GIT_EXECUTION"
	Timeout               = "TIMEOUT"
	Canceled              = "CANCELED"
	PermissionDenied      = "PERMISSION_DENIED"
	OutputParse           = "OUTPUT_PARSE"
	OutputLimit           = "OUTPUT_LIMIT"
	RefUnresolved         = "REF_UNRESOLVED"
	ObjectUnavailable     = "OBJECT_UNAVAILABLE"
	StateChanged          = "STATE_CHANGED"
	EnvironmentPolicy     = "ENVIRONMENT_POLICY"
	WorktreeRegistration  = "WORKTREE_REGISTRATION"
)

type GitCommandResult struct {
	CommandKind                     string
	Started                         bool
	ExitCode                        *int
	Stdout, Stderr                  []byte
	TimedOut, Canceled, OutputLimit bool
	Duration                        time.Duration
}

type GitError struct {
	Kind, Stage, Message string
	Result               *GitCommandResult
	Cause                error
}

func (e *GitError) Error() string { return e.Kind + " (" + e.Stage + "): " + e.Message }
func (e *GitError) Unwrap() error { return e.Cause }
