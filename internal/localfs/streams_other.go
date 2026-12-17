//go:build !windows

package localfs

// Write operations on these hosts remain uncertified. Native NTFS stream
// enumeration is Windows-specific and is not inferred from this result.
func NamedStreams(path string) (bool, error) { return false, nil }
