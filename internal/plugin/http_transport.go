package plugin

import (
	"context"
	"net/http"
)

type transportKey struct{}

// WithHTTPTransport scopes installation/catalog networking to one host request,
// without global client replacement or changing plugin network permissions.
func WithHTTPTransport(ctx context.Context, transport http.RoundTripper) context.Context {
	return context.WithValue(ctx, transportKey{}, transport)
}
func scopedClient(ctx context.Context, fallback *http.Client) *http.Client {
	transport, _ := ctx.Value(transportKey{}).(http.RoundTripper)
	if transport == nil {
		return fallback
	}
	copy := *fallback
	copy.Transport = transport
	return &copy
}

// SetHTTPTransport is set before first execution. The transport may consult a
// concurrency-safe policy for later settings changes; no live VM is reset.
func (p *Plugin) SetHTTPTransport(transport http.RoundTripper) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.httpTransport = transport
}
