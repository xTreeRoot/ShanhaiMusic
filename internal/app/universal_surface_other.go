//go:build !darwin

package app

type universalSurface struct{}

func newUniversalSurface() *universalSurface  { return &universalSurface{} }
func (*universalSurface) NativeView() uintptr { return 0 }
func (*universalSurface) Close()              {}
