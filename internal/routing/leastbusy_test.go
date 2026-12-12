// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package routing

import (
	"reflect"
	"testing"
)

func TestLeastBusyOrder(t *testing.T) {
	tests := []struct {
		name     string
		models   []string
		inflight []int
		want     []string
	}{
		{"idle keeps stored order", []string{"a/m1", "b/m2", "c/m3"}, []int{0, 0, 0}, []string{"a/m1", "b/m2", "c/m3"}},
		{"least busy first", []string{"a/m1", "b/m2", "c/m3"}, []int{5, 1, 3}, []string{"b/m2", "c/m3", "a/m1"}},
		{"ties stable", []string{"a/m1", "b/m2", "c/m3"}, []int{2, 0, 2}, []string{"b/m2", "a/m1", "c/m3"}},
		{"missing counts are zero", []string{"a/m1", "b/m2"}, []int{4}, []string{"b/m2", "a/m1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LeastBusyOrder(tt.models, tt.inflight); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("LeastBusyOrder = %v, want %v", got, tt.want)
			}
		})
	}
}
