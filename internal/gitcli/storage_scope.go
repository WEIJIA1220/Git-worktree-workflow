package gitcli

import (
	"context"
	"os"
	"path/filepath"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

// A Ref cannot retain objects whose local pathname is a link to outside storage.
// Bound the metadata traversal; an incomplete check never reports LOCAL.
func objectStorageKind(ctx context.Context, root string) (string, error) {
	kind := "LOCAL"
	count := 0
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return metadataError(walkErr)
		}
		if err := ctx.Err(); err != nil {
			return contextError(err)
		}
		count++
		if count > 100000 {
			return baError(core.OutputLimit, "object_storage", "object storage inventory exceeds limit")
		}
		info, err := entry.Info()
		if err != nil {
			return metadataError(err)
		}
		if localfs.Unsupported(info) || !info.IsDir() && !info.Mode().IsRegular() {
			kind = "EXTERNAL"
			if entry.IsDir() {
				return filepath.SkipDir
			}
		}
		return nil
	})
	return kind, err
}
