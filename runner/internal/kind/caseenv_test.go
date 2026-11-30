package kind

import (
	"testing"
	"time"
)

func TestSettled(t *testing.T) {
	t0 := time.Date(2026, 11, 30, 16, 0, 0, 0, time.UTC)
	v1 := map[string]string{"listener~8080": "1"}
	v2 := map[string]string{"listener~8080": "2"}
	tests := []struct {
		name string
		prev *versionRead
		cur  versionRead
		want bool
	}{
		{"first read", nil, versionRead{t0, v1}, false},
		{"same versions a second apart", &versionRead{t0, v1}, versionRead{t0.Add(time.Second), v1}, true},
		{"same versions too soon", &versionRead{t0, v1}, versionRead{t0.Add(500 * time.Millisecond), v1}, false},
		{"versions moved", &versionRead{t0, v1}, versionRead{t0.Add(2 * time.Second), v2}, false},
		{"no route config yet, twice", &versionRead{t0, map[string]string{}}, versionRead{t0.Add(time.Second), map[string]string{}}, true},
	}
	for _, tt := range tests {
		if got := settled(tt.prev, tt.cur); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
