package core

import "context"

type IdentityMatch string

const (
	IdentityMatchMatch    IdentityMatch = "MATCH"
	IdentityMatchPartial  IdentityMatch = "PARTIAL"
	IdentityMatchMismatch IdentityMatch = "MISMATCH"
)

// SameRepository compares observations collected in the same host process.
// It neither reads the filesystem nor grants permission for a later operation.
func SameRepository(left, right RepositoryIdentity) IdentityMatch {
	knownKind := func(s string) bool { return s == "NORMAL" || s == "BARE_COMMON" }
	knownFormat := func(s string) bool { return s == "sha1" || s == "sha256" }
	if knownKind(left.CommonRepositoryKind) && knownKind(right.CommonRepositoryKind) &&
		left.CommonRepositoryKind != right.CommonRepositoryKind {
		return IdentityMatchMismatch
	}
	if knownFormat(left.ObjectFormat) && knownFormat(right.ObjectFormat) &&
		left.ObjectFormat != right.ObjectFormat {
		return IdentityMatchMismatch
	}
	l, r := left.CommonDirIdentity, right.CommonDirIdentity
	available := func(d DirectoryIdentity) bool {
		return d.State == "AVAILABLE" && d.Scheme != "" && d.Volume != "" && d.FileID != ""
	}
	if !available(l) || !available(r) || l.Scheme != r.Scheme {
		return IdentityMatchPartial
	}
	if l.Volume != r.Volume || l.FileID != r.FileID {
		return IdentityMatchMismatch
	}
	if !knownKind(left.CommonRepositoryKind) || !knownKind(right.CommonRepositoryKind) ||
		!knownFormat(left.ObjectFormat) || !knownFormat(right.ObjectFormat) {
		return IdentityMatchPartial
	}
	return IdentityMatchMatch
}

// RepositoryDiscovery keeps the Core dependent only on the discovery port.
type RepositoryDiscovery struct{ port DiscoveryPort }

func NewRepositoryDiscovery(port DiscoveryPort) *RepositoryDiscovery {
	return &RepositoryDiscovery{port: port}
}
func (d *RepositoryDiscovery) Discover(ctx context.Context, path string) (DiscoveryResult, error) {
	if d == nil || d.port == nil {
		return DiscoveryResult{}, &GitError{Kind: InvalidArgument, Stage: "discover", Message: "discovery port is required"}
	}
	// Capability probing is performed in the adapter's actual repository scope.
	// An initial UNVERIFIED snapshot must not prevent the probe itself.
	return d.port.Discover(ctx, path)
}
