package app

import (
	"github.com/ebitengine/purego/objc"
	_ "github.com/egoist/mygo/native"
)

type universalSurface struct{ view objc.ID }

func newUniversalSurface() *universalSurface {
	return &universalSurface{objc.ID(objc.GetClass("NSView")).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("init"))}
}
func (s *universalSurface) NativeView() uintptr { return uintptr(s.view) }
func (s *universalSurface) Close() {
	if s.view != 0 {
		s.view.Send(objc.RegisterName("removeFromSuperview"))
		s.view.Send(objc.RegisterName("release"))
		s.view = 0
	}
}
