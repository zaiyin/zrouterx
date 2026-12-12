// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package warpegress

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Endpoint mode: operator-run WARP sidecars instead of the local Docker
// container. The container lane needs a docker CLI on the host, which does
// not exist when ZRouterX itself runs in Docker (Matsumoto's live: Docker on
// an OpenWrt router). In endpoint mode the operator runs one or more WARP
// clients beside the gateway (e.g. a warp-socks container on the router)
// and lists their socks5:// or http:// proxy URLs in settings; rotation
// switches the egress to the next healthy endpoint instead of recreating a
// container. One endpoint still rotates identity only when the sidecar
// itself re-registers — the gateway cannot do that for it, and the UI says
// so.
//
// WARNING (also shown in the dashboard): rotating egress to escape a free
// lane's per-IP rate limit is rate-limit evasion. It can violate the
// provider's terms and get the egress addresses — or the account — banned.
// The lane ships OFF and the risk is the operator's.

// MaxEndpoints bounds the rotation list.
const MaxEndpoints = 8

// ProbeFunc reports whether one endpoint answers. Injected so tests run
// offline; the default TCP-dials the endpoint host.
type ProbeFunc func(ctx context.Context, endpoint string) bool

// EndpointRotator tracks the current sidecar endpoint and rotates on
// refusal. Safe for concurrent use.
type EndpointRotator struct {
	mu        sync.Mutex
	endpoints []string
	current   int
	probe     ProbeFunc
	// healthy caches the last probe verdict per endpoint so a request does
	// not pay a dial per dispatch; Rotate re-probes.
	healthy map[string]bool
}

// NewEndpointRotator builds a rotator over validated endpoints. Invalid
// entries are dropped; an empty result means endpoint mode is not armed.
func NewEndpointRotator(endpoints []string, probe ProbeFunc) *EndpointRotator {
	valid := ValidEndpoints(endpoints)
	if probe == nil {
		probe = tcpProbe
	}
	return &EndpointRotator{endpoints: valid, probe: probe, healthy: map[string]bool{}}
}

// ValidEndpoints filters a settings list down to dialable proxy URLs.
func ValidEndpoints(endpoints []string) []string {
	out := make([]string, 0, len(endpoints))
	seen := map[string]bool{}
	for _, e := range endpoints {
		e = strings.TrimSpace(e)
		if e == "" || seen[e] || !validEndpoint(e) {
			continue
		}
		seen[e] = true
		out = append(out, e)
		if len(out) >= MaxEndpoints {
			break
		}
	}
	return out
}

func validEndpoint(e string) bool {
	u, err := url.Parse(e)
	if err != nil || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "socks5", "socks5h", "http", "https":
		return true
	}
	return false
}

// Endpoints returns the configured list (copy).
func (r *EndpointRotator) Endpoints() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.endpoints...)
}

// Current returns the endpoint requests should leave through now, probing
// forward from the current slot until a healthy one answers. ok=false when
// no endpoint is healthy (or none configured): the caller then decides
// between direct fallback and fail-closed.
func (r *EndpointRotator) Current(ctx context.Context) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.endpoints) == 0 {
		return "", false
	}
	for i := 0; i < len(r.endpoints); i++ {
		idx := (r.current + i) % len(r.endpoints)
		ep := r.endpoints[idx]
		if healthy, known := r.healthy[ep]; known {
			if healthy {
				r.current = idx
				return ep, true
			}
			continue
		}
		if r.probe(ctx, ep) {
			r.healthy[ep] = true
			r.current = idx
			return ep, true
		}
		r.healthy[ep] = false
	}
	return "", false
}

// RotateResult mirrors the container lane's shape for the handler message.
type EndpointRotateResult struct {
	OK       bool
	Endpoint string
	Reused   bool // only one endpoint: nothing to switch to
}

// Rotate advances to the next healthy endpoint after a refusal. The refused
// endpoint is marked unhealthy so Current stops handing it out until a later
// rotation re-probes it.
func (r *EndpointRotator) Rotate(ctx context.Context) EndpointRotateResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.endpoints) == 0 {
		return EndpointRotateResult{}
	}
	refused := r.endpoints[r.current]
	r.healthy[refused] = false
	if len(r.endpoints) == 1 {
		return EndpointRotateResult{OK: false, Endpoint: refused, Reused: true}
	}
	for i := 1; i < len(r.endpoints); i++ {
		idx := (r.current + i) % len(r.endpoints)
		ep := r.endpoints[idx]
		// Re-probe on rotation: health may have changed since the cache.
		if r.probe(ctx, ep) {
			r.healthy[ep] = true
			r.current = idx
			return EndpointRotateResult{OK: true, Endpoint: ep}
		}
		r.healthy[ep] = false
	}
	return EndpointRotateResult{OK: false, Endpoint: refused}
}

// tcpProbe dials the endpoint host. A sidecar that accepts TCP is up; whether
// WARP behind it is registered is the sidecar's own health surface, which
// the gateway cannot see — the refusal path is the real signal.
func tcpProbe(ctx context.Context, endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	host := u.Host
	if u.Port() == "" {
		switch u.Scheme {
		case "socks5", "socks5h":
			host = net.JoinHostPort(u.Hostname(), "1080")
		case "https":
			host = net.JoinHostPort(u.Hostname(), "443")
		default:
			host = net.JoinHostPort(u.Hostname(), "80")
		}
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", host)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// sharedRotator is the process-wide endpoint rotator. Settings are re-read
// per request, so the rotator is keyed by the endpoint list: same list, same
// rotation state; a changed list starts fresh.
var sharedRotator struct {
	mu  sync.Mutex
	key string
	rot *EndpointRotator
}

// RotatorFor returns the shared rotator for an endpoint list.
func RotatorFor(endpoints []string) *EndpointRotator {
	valid := ValidEndpoints(endpoints)
	key := strings.Join(valid, "\n")
	sharedRotator.mu.Lock()
	defer sharedRotator.mu.Unlock()
	if sharedRotator.rot == nil || sharedRotator.key != key {
		sharedRotator.key = key
		sharedRotator.rot = NewEndpointRotator(valid, nil)
	}
	return sharedRotator.rot
}

// DescribeEndpoints is the one-line status the dashboard shows.
func DescribeEndpoints(endpoints []string) string {
	if len(endpoints) == 0 {
		return "container mode"
	}
	return fmt.Sprintf("%d sidecar endpoint(s)", len(endpoints))
}
