//go:build !windows

package main

// attachParentConsole is a no-op outside Windows, where a process started from a
// terminal already has that terminal.
func attachParentConsole() {}

func setupGuiOutput() {}
