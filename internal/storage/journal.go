// Package storage persists metadata only, outside the worktree being removed.
package storage

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

const Schema = "1"
const Limit = 16 << 20

type journalNamespace string

const (
	cleanupOperations journalNamespace = "operations"
	finishOperations  journalNamespace = "finish-operations"
)

var validID = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Error struct{ Code string }

func (e *Error) Error() string  { return e.Code }
func failure(code string) error { return &Error{Code: code} }

type Operation struct {
	Schema    string          `json:"schema_version"`
	ID        string          `json:"operation_id"`
	Sequence  int             `json:"sequence"`
	Previous  string          `json:"previous_digest"`
	Digest    string          `json:"digest"`
	State     string          `json:"state"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
	Snapshot  json.RawMessage `json:"snapshot"`
	BackupRef string          `json:"backup_ref"`
	Reason    string          `json:"reason_code"`
	Kind      string          `json:"operation_kind,omitempty"`
	Finish    *FinishEvent    `json:"finish,omitempty"`
}

type Journal struct{ root string }

func New(common string) *Journal { return &Journal{root: filepath.Join(common, "wtg")} }
func NewID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", failure("RANDOM_FAILED")
	}
	return hex.EncodeToString(raw), nil
}
func ValidateID(id string) bool { return validID.MatchString(id) }
func (j *Journal) prepareDir(path string) error {
	if !filepath.IsAbs(j.root) || localfs.CheckAncestors(path) != nil {
		return failure("STORAGE_PATH")
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return failure("STORAGE_WRITE")
	}
	if err := localfs.CheckAncestors(path); err != nil {
		return failure("STORAGE_PATH")
	}
	return nil
}

func (j *Journal) Create(snapshot json.RawMessage, state string) (Operation, error) {
	return j.create(cleanupOperations, snapshot, state, nil)
}

func (j *Journal) CreateCleanupLocked(lease *Lease, snapshot json.RawMessage, state string) (Operation, error) {
	unlock, err := lease.hold(j)
	if err != nil {
		return Operation{}, err
	}
	defer unlock()
	return j.create(cleanupOperations, snapshot, state, lease)
}

func (j *Journal) create(namespace journalNamespace, snapshot json.RawMessage, state string, lease *Lease) (Operation, error) {
	if err := j.prepareDir(filepath.Join(j.root, string(namespace))); err != nil {
		return Operation{}, err
	}
	id, err := NewID()
	if err != nil {
		return Operation{}, err
	}
	dir, present, err := j.locate(namespace, id)
	if err != nil {
		return Operation{}, err
	}
	if present {
		return Operation{}, failure("STORAGE_EXISTS")
	}
	if lease != nil {
		if err = lease.checkLocked(j); err != nil {
			return Operation{}, err
		}
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return Operation{}, failure("STORAGE_WRITE")
	}
	now := time.Now().UTC()
	op := Operation{Schema: Schema, ID: id, State: state, CreatedAt: now, UpdatedAt: now, Snapshot: snapshot}
	if namespace == finishOperations {
		op.Kind, op.Schema = FinishKind, FinishSchema
	}
	return j.write(namespace, op, lease)
}

func (j *Journal) Append(previous Operation, state, backup, reason string) (Operation, error) {
	return j.appendCleanup(nil, previous, state, backup, reason)
}

func (j *Journal) AppendCleanupLocked(lease *Lease, previous Operation, state, backup, reason string) (Operation, error) {
	unlock, err := lease.hold(j)
	if err != nil {
		return Operation{}, err
	}
	defer unlock()
	return j.appendCleanup(lease, previous, state, backup, reason)
}

func (j *Journal) appendCleanup(lease *Lease, previous Operation, state, backup, reason string) (Operation, error) {
	current, err := j.Read(previous.ID)
	if err != nil {
		return Operation{}, err
	}
	if current.Digest != previous.Digest || current.Sequence != previous.Sequence {
		return Operation{}, failure("JOURNAL_CHANGED")
	}
	return j.write(cleanupOperations, nextOperation(current, state, backup, reason), lease)
}

func nextOperation(current Operation, state, backup, reason string) Operation {
	current.Previous = current.Digest
	current.Digest = ""
	current.Sequence++
	current.State = state
	current.BackupRef = backup
	current.Reason = reason
	current.UpdatedAt = time.Now().UTC()
	return current
}

func signature(op Operation) (string, []byte, error) {
	op.Digest = ""
	raw, err := json.Marshal(op)
	if err != nil {
		return "", nil, failure("STORAGE_ENCODING")
	}
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:]), raw, nil
}
func (j *Journal) write(namespace journalNamespace, op Operation, lease *Lease) (Operation, error) {
	if !ValidateID(op.ID) || !json.Valid(op.Snapshot) || op.Sequence < 0 || op.Sequence > 999999 {
		return Operation{}, failure("JOURNAL_INVALID")
	}
	digest, _, err := signature(op)
	if err != nil {
		return Operation{}, err
	}
	op.Digest = digest
	raw, err := json.Marshal(op)
	if err != nil || len(raw) > Limit {
		return Operation{}, failure("STORAGE_LIMIT")
	}
	dir, present, err := j.locate(namespace, op.ID)
	if err != nil {
		return Operation{}, err
	}
	if !present {
		return Operation{}, failure("OPERATION_UNAVAILABLE")
	}
	if err = localfs.CheckAncestors(dir); err != nil {
		return Operation{}, failure("STORAGE_PATH")
	}
	path := filepath.Join(dir, fmt.Sprintf("%06d.json", op.Sequence))
	if lease != nil {
		if err = lease.checkLocked(j); err != nil {
			return Operation{}, err
		}
	}
	if err = exclusive(path, raw); err != nil {
		return Operation{}, err
	}
	saved, err := j.read(namespace, op.ID)
	if err != nil {
		return Operation{}, err
	}
	if saved.Digest != op.Digest {
		return Operation{}, failure("JOURNAL_CHANGED")
	}
	if lease != nil {
		if err = lease.checkLocked(j); err != nil {
			return Operation{}, err
		}
	}
	return saved, nil
}

func (j *Journal) Read(id string) (Operation, error) {
	return j.read(cleanupOperations, id)
}

// ReadBoundCleanup verifies that the complete cleanup chain starts at digest.
func (j *Journal) ReadBoundCleanup(id, digest string) (Operation, error) {
	if !validDigest(digest) {
		return Operation{}, failure("JOURNAL_CORRUPT")
	}
	return j.readBound(cleanupOperations, id, digest)
}

// locate checks both namespaces without interpreting their contents.
func (j *Journal) locate(namespace journalNamespace, id string) (string, bool, error) {
	if !ValidateID(id) {
		return "", false, failure("INVALID_OPERATION_ID")
	}
	var present [2]bool
	var dir string
	order := [2]journalNamespace{namespace, cleanupOperations}
	if namespace == cleanupOperations {
		order[1] = finishOperations
	}
	for i, kind := range order {
		base := filepath.Join(j.root, string(kind))
		if err := localfs.CheckAncestors(base); err != nil {
			return "", false, failure("STORAGE_PATH")
		}
		path := filepath.Join(base, id)
		_, err := os.Lstat(path)
		if err != nil && !os.IsNotExist(err) {
			return "", false, failure("STORAGE_READ")
		}
		present[i] = err == nil
		if i == 0 {
			dir = path
		}
	}
	if present[1] {
		if present[0] {
			return "", false, failure("OPERATION_ID_AMBIGUOUS")
		}
		return "", false, failure("OPERATION_KIND_MISMATCH")
	}
	return dir, present[0], nil
}

func (j *Journal) read(namespace journalNamespace, id string) (Operation, error) {
	return j.readBound(namespace, id, "")
}

func (j *Journal) readBound(namespace journalNamespace, id, firstDigest string) (Operation, error) {
	dir, present, err := j.locate(namespace, id)
	if err != nil {
		return Operation{}, err
	}
	if !present {
		return Operation{}, failure("OPERATION_UNAVAILABLE")
	}
	if err := localfs.CheckAncestors(dir); err != nil {
		return Operation{}, failure("STORAGE_PATH")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Operation{}, failure("OPERATION_UNAVAILABLE")
	}
	if len(entries) == 0 || len(entries) > 1000000 {
		return Operation{}, failure("JOURNAL_CORRUPT")
	}
	var previous Operation
	for n, entry := range entries {
		if entry.Name() != fmt.Sprintf("%06d.json", n) || entry.IsDir() {
			return Operation{}, failure("JOURNAL_CORRUPT")
		}
		raw, err := readRegular(filepath.Join(dir, entry.Name()))
		if err != nil {
			return Operation{}, err
		}
		var op Operation
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if namespace == cleanupOperations {
			// The v1 cleanup decoder also refuses an explicitly empty kind.
			legacy := struct {
				*Operation
				Kind   json.RawMessage `json:"operation_kind"`
				Finish json.RawMessage `json:"finish"`
			}{Operation: &op}
			if err = dec.Decode(&legacy); err != nil || len(legacy.Kind) != 0 || len(legacy.Finish) != 0 {
				return Operation{}, failure("JOURNAL_CORRUPT")
			}
		} else if err = dec.Decode(&op); err != nil {
			return Operation{}, failure("JOURNAL_CORRUPT")
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			return Operation{}, failure("JOURNAL_CORRUPT")
		}
		sum, _, err := signature(op)
		if err != nil || sum != op.Digest || !validGeneration(namespace, op, previous) || op.ID != id || op.Sequence != n || !json.Valid(op.Snapshot) || op.CreatedAt.IsZero() || op.UpdatedAt.Before(op.CreatedAt) {
			return Operation{}, failure("JOURNAL_CORRUPT")
		}
		if n == 0 && firstDigest != "" && op.Digest != firstDigest {
			return Operation{}, failure("JOURNAL_CHANGED")
		}
		if n == 0 && op.Previous != "" || n > 0 && (op.Previous != previous.Digest || !bytes.Equal(op.Snapshot, previous.Snapshot) || !op.CreatedAt.Equal(previous.CreatedAt) || op.UpdatedAt.Before(previous.UpdatedAt)) {
			return Operation{}, failure("JOURNAL_CORRUPT")
		}
		previous = op
	}
	return previous, nil
}

func readRegular(path string) ([]byte, error) {
	if err := localfs.CheckAncestors(path); err != nil {
		return nil, failure("STORAGE_PATH")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, failure("STORAGE_READ")
	}
	if !info.Mode().IsRegular() || localfs.Unsupported(info) || info.Size() > Limit {
		return nil, failure("JOURNAL_CORRUPT")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, failure("STORAGE_READ")
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, Limit+1))
	after, statErr := f.Stat()
	closeErr := f.Close()
	if readErr != nil || statErr != nil || closeErr != nil || len(raw) > Limit || int64(len(raw)) != info.Size() || !os.SameFile(info, after) || !info.ModTime().Equal(after.ModTime()) {
		return nil, failure("STORAGE_READ")
	}
	return raw, nil
}
func exclusive(path string, raw []byte) error {
	_, err := writeExclusive(path, raw)
	return err
}

func writeExclusive(path string, raw []byte) (os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, failure("STORAGE_EXISTS")
		}
		return nil, failure("STORAGE_WRITE")
	}
	n, writeErr := f.Write(raw)
	syncErr := f.Sync()
	info, statErr := f.Stat()
	closeErr := f.Close()
	if writeErr != nil || n != len(raw) || syncErr != nil || statErr != nil || closeErr != nil {
		return nil, failure("STORAGE_WRITE")
	}
	return info, nil
}
