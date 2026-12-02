//go:build !linux

package plg_handler_health

// diskUsage is a no-op on non-Linux platforms (the production image is Linux).
func diskUsage(path string) (total, free uint64, err error) {
	return 0, 0, nil
}
