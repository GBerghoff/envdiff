//go:build !windows

package collector

func getWindowsMemoryGB() int {
	return 0
}
