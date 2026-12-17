// Package core defines Git facts and deterministic read-only analysis.
package core

import (
	"context"
	"time"
)

type CommitID string

type PathEvidence struct {
	Raw, Absolute, AbsoluteState, Resolved, ResolveState string
}

type DirectoryIdentity struct {
	State, Scheme, Volume, FileID string
}

type GitEntry struct {
	Kind      string
	Content   []byte
	Target    PathEvidence
	ReadState string
}

type HeadState struct {
	Kind      string
	Commit    CommitID
	BranchRef string
	Detached  bool
}

type Diagnostic struct{ Kind, Stage, Message string }

const (
	RegistrationNotChecked   = "NOT_CHECKED"
	RegistrationRegistered   = "REGISTERED"
	RegistrationPrunable     = "PRUNABLE"
	RegistrationInconsistent = "INCONSISTENT"
)

type RepositoryIdentity struct {
	EntryPath            PathEvidence
	CommonGitDir         PathEvidence
	CommonDirIdentity    DirectoryIdentity
	CommonRepositoryKind string
	ObjectFormat         string
	ObservedAt           time.Time
}

type WorktreeRecord struct {
	RecordKind, RegisteredPath  string
	Path, GitDir, CommonGitDir  PathEvidence
	GitEntry, AdminBacklink     GitEntry
	Registration                string
	Head                        HeadState
	IsMain, IsLinked, IsCurrent *bool
	Locked, Prunable            *bool
	LockReason, PrunableReason  string
	DirectoryIdentity           DirectoryIdentity
	MetadataState               string
	Diagnostics                 []Diagnostic
	BranchWorktrees             []string
}

type DiscoveryResult struct {
	Repository RepositoryIdentity
	Current    WorktreeRecord
}

type CapabilityState string

const (
	Supported   CapabilityState = "SUPPORTED"
	Unsupported CapabilityState = "UNSUPPORTED"
	Unverified  CapabilityState = "UNVERIFIED"
)

type GitCapabilities struct {
	ExecutablePath, Version string
	Features                map[string]CapabilityState
	Diagnostics             []Diagnostic
}

// DiscoveryPort is deliberately smaller than the eventual P0.1 GitPort.
type DiscoveryPort interface {
	Capabilities(context.Context) (GitCapabilities, error)
	Discover(context.Context, string) (DiscoveryResult, error)
}

// WorktreePort grows the read-only contract without requiring BA/MV methods.
type WorktreePort interface {
	DiscoveryPort
	ListWorktrees(context.Context, RepositoryIdentity) ([]WorktreeRecord, error)
	// ObserveWorktrees checks local associations without resolving every Ref or object.
	ObserveWorktrees(context.Context, RepositoryIdentity, WorktreeRecord, []WorktreeRecord) ([]WorktreeRecord, error)
	InspectWorktree(context.Context, RepositoryIdentity, WorktreeRecord) (WorktreeRecord, error)
}

type WorktreeList struct {
	Repository  RepositoryIdentity
	Records     []WorktreeRecord
	Diagnostics []Diagnostic
}
