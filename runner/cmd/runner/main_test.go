package main

import (
	"runtime/debug"
	"testing"
)

func TestCorpusVersion(t *testing.T) {
	const root = "github.com/DuncanDoyle/kgateway-route-conformance"
	settings := []debug.BuildSetting{{Key: "vcs.revision", Value: "abc123"}, {Key: "vcs.modified", Value: "true"}}
	tests := []struct {
		name string
		bi   *debug.BuildInfo
		want string
	}{
		{"tagged", &debug.BuildInfo{Deps: []*debug.Module{{Path: root, Version: "v0.1.0"}}}, "v0.1.0"},
		{"workspace", &debug.BuildInfo{Deps: []*debug.Module{{Path: root, Version: "(devel)"}}, Settings: settings}, "devel abc123 (modified)"},
		{"missing", &debug.BuildInfo{}, "unknown"},
	}
	for _, tt := range tests {
		if got := corpusVersion(tt.bi); got != tt.want {
			t.Errorf("%s: corpusVersion = %q, want %q", tt.name, got, tt.want)
		}
	}
}
