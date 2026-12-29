//go:build !linux

package panel

func gently(fn func())  { fn() }
func goLast()           {}
func usualPermissions() {}
