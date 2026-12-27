//go:build darwin

package platform

import "os/exec"

// RevealInFileManager opens path in the Finder.
func RevealInFileManager(path string) error {
	return exec.Command("open", path).Start()
}

// RevealFileInFileManager opens the folder containing path with the file selected.
func RevealFileInFileManager(path string) error {
	return exec.Command("open", "-R", path).Start()
}
