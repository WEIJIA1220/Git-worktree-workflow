package gitcli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func environment(source []string, strict bool) ([]string, []core.Diagnostic, error) {
	values := make(map[string]string)
	names := make(map[string]string)
	var diagnostics []core.Diagnostic
	for _, entry := range source {
		// Windows can have =C:=... drive entries. They are not Git variables.
		i := strings.IndexByte(entry, '=')
		if i <= 0 {
			continue
		}
		name, value := entry[:i], entry[i+1:]
		key := name
		if runtime.GOOS == "windows" {
			key = strings.ToUpper(name)
		}
		// Git's environment namespace follows the host's name comparison rules.
		// On Unix, a lowercase git_* name is an unrelated variable.
		gitKey := key
		if strings.HasPrefix(gitKey, "GIT_") {
			switch gitKey {
			case "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM":
				if value == "" || strings.IndexByte(value, 0) >= 0 {
					return nil, nil, envError(gitKey)
				}
				if !strings.EqualFold(value, os.DevNull) {
					if !filepath.IsAbs(value) {
						return nil, nil, envError(gitKey)
					}
					f, err := os.Open(value)
					if err != nil {
						return nil, nil, envError(gitKey)
					}
					info, statErr := f.Stat()
					f.Close()
					if statErr != nil || !info.Mode().IsRegular() {
						return nil, nil, envError(gitKey)
					}
				}
			case "GIT_CONFIG_NOSYSTEM":
				switch strings.ToLower(value) {
				case "true", "false", "yes", "no", "on", "off", "0", "1":
				default:
					return nil, nil, envError(gitKey)
				}
			default:
				known := knownGitVariable(gitKey)
				if strict && !known {
					return nil, nil, envError(gitKey)
				}
				diagnostics = append(diagnostics, core.Diagnostic{Kind: "ENV_STRIPPED", Stage: "environment", Message: gitKey})
				continue
			}
			// Canonicalize Git names on Windows, reject duplicate retained sources.
			key = gitKey
			if _, exists := values[key]; exists {
				return nil, nil, envError(gitKey)
			}
			name = gitKey
		}
		values[key], names[key] = value, name
	}
	for name, value := range map[string]string{
		"GIT_OPTIONAL_LOCKS": "0", "GIT_TERMINAL_PROMPT": "0",
		"GIT_NO_LAZY_FETCH": "1", "GIT_NO_REPLACE_OBJECTS": "1",
	} {
		values[name], names[name] = value, name
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	result := make([]string, 0, len(keys))
	for _, k := range keys {
		result = append(result, names[k]+"="+values[k])
	}
	return result, diagnostics, nil
}

func knownGitVariable(k string) bool {
	for _, prefix := range []string{"GIT_CONFIG_", "GIT_TRACE", "GIT_REDIRECT_", "GIT_SSH", "GIT_ATTR_"} {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	switch k {
	case "GIT_DIR", "GIT_COMMON_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_SHALLOW_FILE", "GIT_REPLACE_REF_BASE",
		"GIT_GRAFT_FILE", "GIT_EXEC_PATH", "GIT_PAGER", "GIT_EDITOR", "GIT_SEQUENCE_EDITOR", "GIT_ASKPASS",
		"GIT_NO_REPLACE_OBJECTS", "GIT_NO_LAZY_FETCH", "GIT_OPTIONAL_LOCKS", "GIT_TERMINAL_PROMPT",
		"GIT_LITERAL_PATHSPECS", "GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM",
		"GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_AUTHOR_DATE", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "GIT_COMMITTER_DATE":
		return true
	}
	return false
}
func envError(name string) error {
	return &core.GitError{Kind: core.EnvironmentPolicy, Stage: "environment", Message: "unsupported environment source: " + name}
}

func resolveGit(explicit string, env []string) (string, error) {
	verify := func(path string) (string, error) {
		if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
			return "", fmt.Errorf("absolute executable required")
		}
		actual, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
		name := filepath.Base(actual)
		if runtime.GOOS == "windows" {
			if !strings.EqualFold(name, "git.exe") {
				return "", fmt.Errorf("Git executable must be git.exe")
			}
		} else if name != "git" {
			return "", fmt.Errorf("Git executable must be git")
		}
		info, err := os.Stat(actual)
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0 {
			return "", fmt.Errorf("Git is not executable")
		}
		file, err := os.Open(actual)
		if err != nil {
			return "", err
		}
		var magic [4]byte
		_, err = io.ReadFull(file, magic[:])
		file.Close()
		if err != nil {
			return "", err
		}
		if string(magic[:2]) == "#!" || runtime.GOOS == "windows" && string(magic[:2]) != "MZ" {
			return "", fmt.Errorf("script wrappers are unsupported")
		}
		return actual, nil
	}
	if explicit != "" {
		p, err := verify(explicit)
		if err != nil {
			return "", &core.GitError{Kind: core.GitUnavailable, Stage: "executable", Message: "invalid explicit Git executable", Cause: err}
		}
		return p, nil
	}
	pathValue := ""
	for _, e := range env {
		i := strings.IndexByte(e, '=')
		if i > 0 && strings.EqualFold(e[:i], "PATH") {
			pathValue = e[i+1:]
		}
	}
	name := "git"
	if runtime.GOOS == "windows" {
		name = "git.exe"
	}
	for _, dir := range filepath.SplitList(pathValue) {
		// Do not search relative PATH entries or the implicit current directory.
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		if p, err := verify(filepath.Join(dir, name)); err == nil {
			return p, nil
		}
	}
	return "", &core.GitError{Kind: core.GitUnavailable, Stage: "executable", Message: "Git was not found in absolute PATH entries"}
}

func parseOID(value, format string) (core.CommitID, error) {
	length := 40
	if format == "sha256" {
		length = 64
	} else if format != "sha1" {
		return "", fmt.Errorf("unknown object format")
	}
	if len(value) != length || strings.Trim(value, "0") == "" {
		return "", fmt.Errorf("invalid object ID")
	}
	for _, c := range value {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return "", fmt.Errorf("invalid object ID")
		}
	}
	return core.CommitID(value), nil
}

func parseBool(value string) (bool, error) {
	if value != "true" && value != "false" {
		return false, fmt.Errorf("invalid Git boolean")
	}
	return strconv.ParseBool(value)
}
