package routeconformance

import "embed"

// embedded holds the corpus of this module version: the cases, the schema the
// loader validates with, and the verified coverage.
//
//go:embed cases schema coverage.yaml
var embedded embed.FS
