//go:build windows

package platform

import "os/exec"

// Neither command may set the no-window SysProcAttr, which hides the Explorer window;
// Start still returns nil, so the click does nothing.

// RevealInFileManager opens path in Explorer.
func RevealInFileManager(path string) error {
	return exec.Command("explorer", path).Start()
}

// RevealFileInFileManager opens the folder containing path with the file selected.
func RevealFileInFileManager(path string) error {
	return exec.Command("explorer", "/select,"+path).Start()
}
