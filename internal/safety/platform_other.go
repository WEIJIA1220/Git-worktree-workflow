//go:build !windows

package safety

func CheckWritePlatform(paths ...string) error { return blocked("PLATFORM_NOT_CERTIFIED") }
