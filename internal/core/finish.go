package core

// FinishPolicy records the effective Target Git context used for a Finish plan.
type FinishPolicy struct {
	GitDirIdentity DirectoryIdentity
	ConfigDigest   string
	HooksPath      string
	Reasons        []string
}

// FinishCommitPolicy binds the configuration, identity, and attribute evidence
// used by a protected ordinary merge.
type FinishCommitPolicy struct {
	FinishPolicy
	Base     CommitID
	Evidence string
}

// FinishMergeState contains observed per-worktree merge markers.
type FinishMergeState struct {
	GitDirIdentity DirectoryIdentity
	MergeHead      CommitID
	Unmerged       bool
	Active         bool
}
