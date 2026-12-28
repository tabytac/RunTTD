//go:build windows || darwin

package main

func noDisplay(open func()) bool {
	open()
	return false
}
