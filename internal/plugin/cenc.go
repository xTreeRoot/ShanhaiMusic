package plugin

import (
	"context"
	"mygo-music/internal/music"
)

// OnCENCAudio binds an implemented, instance-specific preparation policy before
// first execution. Without one, the JS capability is false and encrypted
// resources are rejected instead of passed silently to an ordinary decoder.
func (p *Plugin) OnCENCAudio(prepare func(context.Context, *music.Stream) (*music.Stream, error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.prepareCENC = prepare
}
