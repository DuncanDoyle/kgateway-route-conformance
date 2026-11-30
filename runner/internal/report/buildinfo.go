package report

import (
	"runtime/debug"

	rc "github.com/DuncanDoyle/kgateway-route-conformance"
)

// CorpusVersion returns the version of the root module the runner was built
// with, or "devel" plus the commit in a source build.
func CorpusVersion(bi *debug.BuildInfo) string {
	for _, d := range bi.Deps {
		if d.Path == rc.ModulePath {
			return ModuleVersion(*d, bi)
		}
	}
	return "unknown"
}

// RunnerVersion returns the version of the runner module itself.
func RunnerVersion(bi *debug.BuildInfo) string {
	return ModuleVersion(bi.Main, bi)
}

// ModuleVersion returns m's version, or "devel" plus the build's commit when m
// is built from source.
func ModuleVersion(m debug.Module, bi *debug.BuildInfo) string {
	if m.Replace != nil {
		m = *m.Replace
	}
	if m.Version != "" && m.Version != "(devel)" {
		return m.Version
	}
	v := "devel"
	for _, s := range bi.Settings {
		switch {
		case s.Key == "vcs.revision":
			v += " " + s.Value
		case s.Key == "vcs.modified" && s.Value == "true":
			v += " (modified)"
		}
	}
	return v
}
