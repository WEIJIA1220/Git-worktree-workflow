package storage

import (
	"os"
	"path/filepath"
	"sync"
)

// Lease is an in-process handle for the repository's one Guardian lock.
type Lease struct{ owner *lockOwner }

type lockOwner struct {
	mu                         sync.Mutex
	root, token                string
	rootIdentity, lockIdentity os.FileInfo
	released                   bool
}

// Acquire keeps the original cleanup lock interface.
func (j *Journal) Acquire() (func() error, error) {
	if err := j.prepareDir(filepath.Join(j.root, string(cleanupOperations))); err != nil {
		return nil, err
	}
	lease, err := j.AcquireLease()
	if err != nil {
		return nil, err
	}
	return lease.Release, nil
}

// AcquireLease uses the same lock as cleanup and recovery and never steals it.
func (j *Journal) AcquireLease() (*Lease, error) {
	if err := j.prepareDir(j.root); err != nil {
		return nil, err
	}
	rootInfo, err := os.Stat(j.root)
	if err != nil || !rootInfo.IsDir() {
		return nil, failure("STORAGE_PATH")
	}
	token, err := NewID()
	if err != nil {
		return nil, err
	}
	lockInfo, err := writeExclusive(filepath.Join(j.root, "guardian.lock"), []byte(token))
	if err != nil {
		return nil, failure("GUARDIAN_LOCKED")
	}
	lease := &Lease{owner: &lockOwner{root: j.root, token: token, rootIdentity: rootInfo, lockIdentity: lockInfo}}
	if err = lease.checkLocked(j); err != nil {
		return nil, err
	}
	return lease, nil
}

// Check verifies a live lease with the same journal root.
func (l *Lease) Check(j *Journal) error {
	unlock, err := l.hold(j)
	if err != nil {
		return err
	}
	unlock()
	return nil
}

func (l *Lease) hold(j *Journal) (func(), error) {
	if l == nil || l.owner == nil {
		return nil, failure("LOCK_OWNER_CHANGED")
	}
	l.owner.mu.Lock()
	if err := l.checkLocked(j); err != nil {
		l.owner.mu.Unlock()
		return nil, err
	}
	return l.owner.mu.Unlock, nil
}

func (l *Lease) checkLocked(j *Journal) error {
	o := l.owner
	if j == nil || o.root != j.root {
		return failure("LOCK_SCOPE_MISMATCH")
	}
	if o.released {
		return failure("LOCK_OWNER_CHANGED")
	}
	path := filepath.Join(o.root, "guardian.lock")
	raw, err := readRegular(path)
	root, rootErr := os.Stat(o.root)
	lock, lockErr := os.Lstat(path)
	if err != nil || rootErr != nil || lockErr != nil || string(raw) != o.token ||
		!os.SameFile(o.rootIdentity, root) || !os.SameFile(o.lockIdentity, lock) {
		o.released = true
		return failure("LOCK_OWNER_CHANGED")
	}
	return nil
}

func (l *Lease) Release() error {
	if l == nil || l.owner == nil {
		return failure("LOCK_OWNER_CHANGED")
	}
	unlock, err := l.hold(&Journal{root: l.owner.root})
	if err != nil {
		return err
	}
	defer unlock()
	if err = os.Remove(filepath.Join(l.owner.root, "guardian.lock")); err != nil {
		return failure("LOCK_RELEASE_FAILED")
	}
	l.owner.released = true
	return nil
}
