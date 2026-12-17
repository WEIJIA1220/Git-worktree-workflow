package core

import "context"

// File facts contain metadata and hashes only, never user file/blob contents.
type FileFingerprint struct {
	Path       string            `json:"path"`
	Kind       string            `json:"kind"`
	Size       int64             `json:"size"`
	Mode       uint32            `json:"mode"`
	ModifiedNS int64             `json:"modified_ns"`
	Digest     string            `json:"digest"`
	BlobID     CommitID          `json:"blob_id"`
	Identity   DirectoryIdentity `json:"identity"`
}
type ObjectFact struct {
	OID  CommitID `json:"oid"`
	Kind string   `json:"kind"`
	Size uint64   `json:"size"`
}
type TreeEntry struct {
	Path string   `json:"path"`
	Mode string   `json:"mode"`
	Kind string   `json:"kind"`
	OID  CommitID `json:"oid"`
}
type CheckoutObjects struct {
	Commit          CommitID     `json:"commit"`
	RootTree        CommitID     `json:"root_tree"`
	StorageKind     string       `json:"storage_kind"`
	Checked         bool         `json:"checked"`
	Entries         []TreeEntry  `json:"entries"`
	Objects         []ObjectFact `json:"objects"`
	Transformations []string     `json:"transformations"`
}
type FileState struct {
	Complete         bool              `json:"complete"`
	Head             CommitID          `json:"head"`
	RootIdentity     DirectoryIdentity `json:"root_identity"`
	ParentIdentity   DirectoryIdentity `json:"parent_identity"`
	IndexDigest      string            `json:"index_digest"`
	ConfigDigest     string            `json:"config_digest"`
	DependencyDigest string            `json:"dependency_digest"`
	Files            []FileFingerprint `json:"files"`
	Staged           []string          `json:"staged"`
	ContentMismatch  []string          `json:"content_mismatch"`
	Untracked        []string          `json:"untracked"`
	Ignored          []string          `json:"ignored"`
	HiddenIndex      []string          `json:"hidden_index"`
	Submodules       []string          `json:"submodules"`
	ActiveOperations []string          `json:"active_operations"`
	Unsupported      []string          `json:"unsupported"`
	Checkout         CheckoutObjects   `json:"checkout"`
}
type FileStatePort interface {
	InspectFiles(context.Context, RepositoryIdentity, WorktreeRecord) (FileState, error)
	InspectCheckoutObjects(context.Context, RepositoryIdentity, CommitID) (CheckoutObjects, error)
}
