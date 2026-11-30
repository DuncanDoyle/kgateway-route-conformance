module github.com/DuncanDoyle/kgateway-route-conformance/runner

go 1.24

// Source builds take the root module from go.work. The release PR adds the
// requirement on the root tag; there is no root tag yet.

require go.yaml.in/yaml/v3 v3.0.6
