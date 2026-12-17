//go:build !windows

package localfs

import "os"

func Unsupported(info os.FileInfo) bool { return info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 }

func AccessDenied(err error) bool { return os.IsPermission(err) }
