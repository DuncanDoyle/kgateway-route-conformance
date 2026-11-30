// Command runner is the reference runner of the kgateway route conformance corpus.
// It has one command so far: "version", which prints the runner version and the
// version of the corpus it embeds.
package main

import (
	"fmt"
	"os"
	"runtime/debug"

	routeconformance "github.com/DuncanDoyle/kgateway-route-conformance"
)

func main() {
	if len(os.Args) != 2 || os.Args[1] != "version" {
		fmt.Fprintln(os.Stderr, "usage: runner version")
		os.Exit(2)
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		fmt.Fprintln(os.Stderr, "no build info")
		os.Exit(1)
	}
	fmt.Printf("runner %s\ncorpus %s\n", moduleVersion(bi.Main, bi), corpusVersion(bi))
}

// corpusVersion returns the version of the root module the runner was built with,
// or "devel" plus the commit in a source build.
func corpusVersion(bi *debug.BuildInfo) string {
	for _, d := range bi.Deps {
		if d.Path == routeconformance.ModulePath {
			return moduleVersion(*d, bi)
		}
	}
	return "unknown"
}

// moduleVersion returns m's version, or "devel" plus the build's commit when m is
// built from source.
func moduleVersion(m debug.Module, bi *debug.BuildInfo) string {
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
