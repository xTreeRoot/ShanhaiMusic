package plugin

// WebSignInOptions declares only features implemented by this host policy.
// Ordinary desktop page windows do not support plugin-supplied HTML.
type WebSignInOptions struct {
	HTML bool
}

// OnWebSignIn supplies an instance-specific host policy. Unlike the legacy
// desktop default, this cannot mix different users installing the same plugin.
func (p *Plugin) OnWebSignIn(show func(WebSignIn) (string, error), options ...WebSignInOptions) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.webSignInHandler = show
	p.webSignInHTML = show != nil && len(options) > 0 && options[0].HTML
}
