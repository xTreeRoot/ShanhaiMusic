package plugin

// OnWebSignIn supplies an instance-specific host policy. Unlike the legacy
// desktop default, this cannot mix different users installing the same plugin.
func (p *Plugin) OnWebSignIn(show func(WebSignIn) (string, error)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.webSignInHandler = show
}
