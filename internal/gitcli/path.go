package gitcli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func pathEvidence(raw, base string) core.PathEvidence {
	p := core.PathEvidence{Raw: raw, AbsoluteState: "INVALID", ResolveState: "NOT_CHECKED"}
	if raw == "" || strings.IndexByte(raw, 0) >= 0 {
		return p
	}
	if !supportedPath(raw) {
		p.AbsoluteState = "UNSUPPORTED"
		p.ResolveState = "UNSUPPORTED"
		return p
	}
	value := raw
	if !filepath.IsAbs(value) {
		value = filepath.Join(base, value)
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return p
	}
	p.Absolute, p.AbsoluteState = filepath.Clean(absolute), "AVAILABLE"
	resolved, err := filepath.EvalSymlinks(p.Absolute)
	switch {
	case err == nil:
		p.Resolved, p.ResolveState = resolved, "RESOLVED"
	case errors.Is(err, os.ErrNotExist):
		p.ResolveState = "MISSING"
	default:
		p.ResolveState = "UNREADABLE"
	}
	return p
}

func supportedPath(path string) bool { return runtime.GOOS != "windows" || utf8.ValidString(path) }

func readLimited(path string, limit int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, &core.GitError{Kind: core.OutputLimit, Stage: "metadata", Message: "metadata exceeds resource limit"}
	}
	return data, nil
}

func entryEvidence(path string, limit int) core.GitEntry {
	notChecked := core.PathEvidence{AbsoluteState: "NOT_CHECKED", ResolveState: "NOT_CHECKED"}
	e := core.GitEntry{Kind: "OTHER", ReadState: "NOT_CHECKED", Target: notChecked}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		e.Kind, e.ReadState = "MISSING", "MISSING"
		return e
	}
	if err != nil {
		e.ReadState = "UNREADABLE"
		return e
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		e.Kind = "SYMLINK_OR_REPARSE"
	case info.IsDir():
		e.Kind, e.ReadState = "DIRECTORY", "NOT_APPLICABLE"
	case info.Mode().IsRegular():
		e.Kind = "REGULAR_FILE"
		data, err := readLimited(path, limit)
		if err != nil {
			e.ReadState = "UNREADABLE"
			var ge *core.GitError
			if errors.As(err, &ge) && ge.Kind == core.OutputLimit {
				e.ReadState = "OUTPUT_LIMIT"
			}
			return e
		}
		e.Content, e.ReadState = data, "READABLE"
		if strings.HasPrefix(string(data), "gitdir: ") {
			value := strings.TrimSuffix(string(data[len("gitdir: "):]), "\n")
			e.Target = pathEvidence(value, filepath.Dir(path))
		}
	}
	return e
}
