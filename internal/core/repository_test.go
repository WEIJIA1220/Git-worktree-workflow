package core

import (
	"context"
	"errors"
	"testing"
)

func TestSameRepository(t *testing.T) {
	base := RepositoryIdentity{CommonRepositoryKind: "NORMAL", ObjectFormat: "sha1",
		CommonDirIdentity: DirectoryIdentity{State: "AVAILABLE", Scheme: "TEST", Volume: "v", FileID: "a"}}
	tests := []struct {
		name   string
		mutate func(*RepositoryIdentity)
		want   IdentityMatch
	}{
		{"same", func(*RepositoryIdentity) {}, IdentityMatchMatch},
		{"alias", func(r *RepositoryIdentity) {
			r.CommonGitDir.Absolute = "/different-alias"
			r.EntryPath.Raw = "elsewhere"
		}, IdentityMatchMatch},
		{"different id", func(r *RepositoryIdentity) { r.CommonDirIdentity.FileID = "b" }, IdentityMatchMismatch},
		{"different volume", func(r *RepositoryIdentity) { r.CommonDirIdentity.Volume = "other" }, IdentityMatchMismatch},
		{"kind conflict", func(r *RepositoryIdentity) { r.CommonRepositoryKind = "BARE_COMMON" }, IdentityMatchMismatch},
		{"format conflict", func(r *RepositoryIdentity) { r.ObjectFormat = "sha256" }, IdentityMatchMismatch},
		{"unknown kind", func(r *RepositoryIdentity) { r.CommonRepositoryKind = "UNKNOWN" }, IdentityMatchPartial},
		{"unknown format", func(r *RepositoryIdentity) { r.ObjectFormat = "" }, IdentityMatchPartial},
		{"missing identity", func(r *RepositoryIdentity) { r.CommonDirIdentity.State = "UNSUPPORTED" }, IdentityMatchPartial},
		{"partial identity", func(r *RepositoryIdentity) { r.CommonDirIdentity.FileID = "" }, IdentityMatchPartial},
		{"different scheme", func(r *RepositoryIdentity) { r.CommonDirIdentity.Scheme = "OTHER" }, IdentityMatchPartial},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			right := base
			tt.mutate(&right)
			if got := SameRepository(base, right); got != tt.want {
				t.Fatalf("got %s want %s", got, tt.want)
			}
		})
	}
	for _, samePath := range []bool{false, true} {
		l, r := base, base
		l.CommonDirIdentity = DirectoryIdentity{}
		r.CommonDirIdentity = DirectoryIdentity{}
		l.CommonGitDir.Absolute = "/a"
		r.CommonGitDir.Absolute = "/b"
		if samePath {
			r.CommonGitDir = l.CommonGitDir
		}
		if SameRepository(l, r) != IdentityMatchPartial {
			t.Fatal("paths must not prove identity")
		}
	}
}

type discoveryFake struct {
	result DiscoveryResult
	err    error
	calls  int
}

func (f *discoveryFake) Capabilities(context.Context) (GitCapabilities, error) {
	panic("Core must not require repo-independent capability proof")
}
func (f *discoveryFake) Discover(context.Context, string) (DiscoveryResult, error) {
	f.calls++
	return f.result, f.err
}
func TestDiscoveryUsesSmallPort(t *testing.T) {
	expected := errors.New("read failed")
	fake := &discoveryFake{err: expected}
	_, err := NewRepositoryDiscovery(fake).Discover(context.Background(), "path")
	if !errors.Is(err, expected) || fake.calls != 1 {
		t.Fatal("Core did not preserve adapter failure")
	}
	if _, err = NewRepositoryDiscovery(nil).Discover(context.Background(), "path"); err == nil {
		t.Fatal("nil port accepted")
	}
}
func TestGitErrorUnwrap(t *testing.T) {
	cause := errors.New("cause")
	err := &GitError{Kind: GitExecution, Stage: "test", Message: "failed", Cause: cause}
	if !errors.Is(err, cause) || err.Error() == "" {
		t.Fatal("error chain lost")
	}
}
