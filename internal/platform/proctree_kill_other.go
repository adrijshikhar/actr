//go:build !unix

package platform

// Without process groups only the output pipes are closed.
func killLeftoverGroup(int) {}
