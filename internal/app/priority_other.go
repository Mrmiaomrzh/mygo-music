//go:build !windows

package app

// setApplicationPriority does nothing where the system has no priority class
// for the app to ask for.
func setApplicationPriority(bool) {}
