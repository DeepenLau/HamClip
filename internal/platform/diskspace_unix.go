//go:build !windows

package platform

import "golang.org/x/sys/unix"

// FreeDiskSpace is how many bytes the user may still write to the volume
// that holds dir.
func FreeDiskSpace(dir string) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}
