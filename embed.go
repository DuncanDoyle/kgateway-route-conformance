package routeconformance

import "embed"

// embedded holds the corpus of this module version: the cases, the schema the
// loader validates with, the verified coverage and the pinned patches.
//
//go:embed cases schema coverage.yaml versions.yaml
var embedded embed.FS
