//go:build !darwin

package platform

// bundleConfigDir always reports false: only macOS runs executables from app bundles.
func bundleConfigDir() (string, bool) { return "", false }

func onReadOnlyVolume(string) bool { return false }
