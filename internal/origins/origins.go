// Package origins knows the Hub's own origin and the origin of every system:
// each system lives at its own host, made from its route and the systems
// URL pattern (HUB_SYSTEMS_URL), such as https://{rota}.sistemas.empresa.
package origins

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Placeholder marks where the route goes in the systems URL pattern.
const Placeholder = "{rota}"

var routePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// ValidRoute reports whether route can be a system's route: one DNS label of
// lowercase letters, digits and hyphens.
func ValidRoute(route string) bool { return routePattern.MatchString(route) }

// Origins holds the Hub's origin and the pattern of the systems' origins.
type Origins struct {
	hub    string // scheme://host[:port], no trailing slash
	hubKey string // host[:port] as compared with requests
	scheme string
	suffix string // what follows the route in the host, such as ".sistemas.empresa"
	port   string // explicit, non-default port, or ""
}

// Parse reads the Hub's public URL and the systems URL pattern. The pattern
// must put {rota} as the first label of the host and carry no path, and a
// system's host must never be the Hub's.
func Parse(hubURL, systemsPattern string) (Origins, error) {
	hub, err := url.Parse(strings.TrimSuffix(hubURL, "/"))
	if err != nil || (hub.Scheme != "http" && hub.Scheme != "https") || hub.Host == "" || hub.Path != "" {
		return Origins{}, fmt.Errorf("HUB_PUBLIC_URL deve ser um endereço http(s) sem caminho, como https://hub.empresa")
	}
	bad := fmt.Errorf("HUB_SYSTEMS_URL deve ser um endereço com %s no primeiro nome do host e sem caminho, como https://%s.sistemas.empresa", Placeholder, Placeholder)
	p := strings.TrimSuffix(systemsPattern, "/")
	if strings.Count(p, Placeholder) != 1 {
		return Origins{}, bad
	}
	u, err := url.Parse(strings.Replace(p, Placeholder, "rota", 1))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Path != "" || u.RawQuery != "" || u.User != nil {
		return Origins{}, bad
	}
	host := strings.ToLower(u.Hostname())
	if !strings.HasPrefix(host, "rota.") || !strings.HasPrefix(strings.ToLower(u.Host), "rota.") || len(host) <= len("rota.") {
		return Origins{}, bad
	}
	o := Origins{
		hub:    hub.Scheme + "://" + strings.ToLower(hub.Host),
		hubKey: hostKey(hub.Scheme, strings.ToLower(hub.Host)),
		scheme: u.Scheme,
		suffix: host[len("rota"):],
		port:   portOf(u.Scheme, u.Port()),
	}
	if _, ok := o.RouteForHost(o.hubKey); ok {
		return Origins{}, fmt.Errorf("o host do Hub não pode ser o endereço de um sistema em HUB_SYSTEMS_URL")
	}
	return o, nil
}

// Hub is the Hub's origin, such as https://hub.empresa.
func (o Origins) Hub() string { return o.hub }

// System is the origin of the system with this route, such as
// https://cadastro-pets.sistemas.empresa.
func (o Origins) System(route string) string {
	h := route + o.suffix
	if o.port != "" {
		h += ":" + o.port
	}
	return o.scheme + "://" + h
}

// IsHub reports whether the request host (the Host header) is the Hub's.
func (o Origins) IsHub(host string) bool {
	return o.hub != "" && hostKey(o.scheme, strings.ToLower(host)) == o.hubKey
}

// RouteForHost returns the route whose origin has this request host.
func (o Origins) RouteForHost(host string) (string, bool) {
	if o.suffix == "" {
		return "", false
	}
	h, port := splitHost(strings.ToLower(host))
	if portOf(o.scheme, port) != o.port || !strings.HasSuffix(h, o.suffix) {
		return "", false
	}
	route := strings.TrimSuffix(h, o.suffix)
	if !ValidRoute(route) {
		return "", false
	}
	return route, true
}

// SameOrigin reports whether origin (an Origin header) is the origin served
// for this request host.
func SameOrigin(origin, scheme, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Scheme, scheme) && hostKey(u.Scheme, strings.ToLower(u.Host)) == hostKey(scheme, strings.ToLower(host))
}

// Scheme is the scheme the systems are served with.
func (o Origins) Scheme() string { return o.scheme }

// HubScheme is the scheme of the Hub's origin.
func (o Origins) HubScheme() string {
	if i := strings.Index(o.hub, "://"); i > 0 {
		return o.hub[:i]
	}
	return ""
}

func splitHost(h string) (string, string) {
	if host, port, err := net.SplitHostPort(h); err == nil {
		return host, port
	}
	return h, ""
}

func portOf(scheme, port string) string {
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		return ""
	}
	return port
}

func hostKey(scheme, h string) string {
	host, port := splitHost(h)
	if p := portOf(scheme, port); p != "" {
		return host + ":" + p
	}
	return host
}
