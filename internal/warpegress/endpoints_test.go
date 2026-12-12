// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package warpegress

import (
	"context"
	"testing"
)

func TestValidEndpoints(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want int
	}{
		{"socks and http kept", []string{"socks5://127.0.0.1:1080", "http://10.0.0.1:9091"}, 2},
		{"junk dropped", []string{"", "ftp://x:21", "127.0.0.1:1080", "socks5://"}, 0},
		{"dupes dropped", []string{"socks5://a:1080", "socks5://a:1080"}, 1},
		{"capped", []string{"socks5://a:1", "socks5://b:2", "socks5://c:3", "socks5://d:4", "socks5://e:5", "socks5://f:6", "socks5://g:7", "socks5://h:8", "socks5://i:9"}, MaxEndpoints},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ValidEndpoints(tt.in); len(got) != tt.want {
				t.Errorf("ValidEndpoints(%v) = %v, want %d entries", tt.in, got, tt.want)
			}
		})
	}
}

func TestEndpointRotatorCurrentAndRotate(t *testing.T) {
	health := map[string]bool{"socks5://a:1080": true, "socks5://b:1080": true, "socks5://c:1080": false}
	r := NewEndpointRotator([]string{"socks5://a:1080", "socks5://b:1080", "socks5://c:1080"},
		func(_ context.Context, ep string) bool { return health[ep] })
	ctx := context.Background()

	if ep, ok := r.Current(ctx); !ok || ep != "socks5://a:1080" {
		t.Fatalf("Current = %q,%v want a,true", ep, ok)
	}
	res := r.Rotate(ctx)
	if !res.OK || res.Endpoint != "socks5://b:1080" {
		t.Fatalf("Rotate = %+v want ok b", res)
	}
	if ep, ok := r.Current(ctx); !ok || ep != "socks5://b:1080" {
		t.Fatalf("Current after rotate = %q,%v want b,true", ep, ok)
	}
	// b refused next; c is unhealthy, a re-probes healthy on rotation.
	res = r.Rotate(ctx)
	if !res.OK || res.Endpoint != "socks5://a:1080" {
		t.Fatalf("second Rotate = %+v want ok a (c unhealthy skipped)", res)
	}
}

func TestEndpointRotatorAllUnhealthyAndSingle(t *testing.T) {
	ctx := context.Background()
	dead := NewEndpointRotator([]string{"socks5://a:1080", "socks5://b:1080"},
		func(context.Context, string) bool { return false })
	if _, ok := dead.Current(ctx); ok {
		t.Error("Current with all endpoints dead must report ok=false")
	}
	if res := dead.Rotate(ctx); res.OK {
		t.Error("Rotate with all endpoints dead must report OK=false")
	}
	single := NewEndpointRotator([]string{"socks5://a:1080"},
		func(context.Context, string) bool { return true })
	if res := single.Rotate(ctx); !res.Reused || res.OK {
		t.Errorf("single-endpoint Rotate = %+v want Reused, not OK", res)
	}
	empty := NewEndpointRotator(nil, nil)
	if _, ok := empty.Current(ctx); ok {
		t.Error("empty rotator Current must report ok=false")
	}
}
