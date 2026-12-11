package provider

import (
	"net"
	"net/http"
	"net/url"

	"github.com/numinance/numinance-spec/plugins/official/internal/ghprovider"
)

// Live is the http.RoundTripper of a launched live provider. It sends a request for APIHost to the egress proxy listener of the
// handle the request carries, as an absolute-form plain HTTP request for graph.microsoft.com:443 (the proxy terminates it, checks the
// destination against the manifest's allow-list, injects the Graph token it holds for the handle and re-originates it over TLS).
// It never opens a connection to Graph or any other address, and never sends a request that has no handle the host gave a proxy
// for or that names any other host.
type Live struct {
	rt *http.Transport
}

// NewLive returns the transport over routes, the table the host's Credential answers fill.
func NewLive(routes *ghprovider.Routes) *Live {
	return &Live{rt: &http.Transport{
		// Per request, so a connection is only ever made to the proxy of that request's handle; there is no ambient proxy.
		Proxy: func(req *http.Request) (*url.URL, error) {
			ap, ok := routes.ProxyFor(req.Header.Get(ghprovider.HandleHeader))
			if !ok {
				return nil, ghprovider.ErrNoEgress
			}
			return &url.URL{Scheme: "http", Host: ap.String()}, nil
		},
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     false,
		ResponseHeaderTimeout: callTimeout,
	}}
}

// RoundTrip implements http.RoundTripper.
func (l *Live) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get(ghprovider.HandleHeader) == "" || req.URL.Scheme != "https" || req.URL.Host != APIHost || req.URL.User != nil {
		return nil, ghprovider.ErrNoEgress
	}
	out := req.Clone(req.Context())
	// The scheme is http because the sandbox side of the proxy speaks plain HTTP; the port says the proxy must use TLS upstream.
	out.URL.Scheme = "http"
	out.URL.Host = net.JoinHostPort(APIHost, "443")
	out.Host = out.URL.Host
	return l.rt.RoundTrip(out)
}
