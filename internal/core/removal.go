package core

// RemovalFacts are observations; only Safety can decide whether they confirm an operation.
type RemovalFacts struct {
	PathAbsent   bool
	Registered   bool
	BranchExists bool
	BranchCommit CommitID
}
