// Package routeconformance loads the kgateway route conformance corpus: request-level
// cases that state which HTTPRoute rule handles a request on kgateway, per minor.
//
// [Load] reads the corpus embedded in this module, and [LoadFS] reads one from any
// [io/fs.FS] laid out like the repository root. A load validates every case against
// the v1alpha1 JSON Schema and the loader checks of the design, and returns:
//
//   - per case, the object set a predictor needs: the case's resources, derived
//     Namespaces and marker Services, all with synthetic creation timestamps;
//   - per request and minor, exactly one effective expectation, with the evidence
//     class of each field;
//   - the cases this loader is too old to read, as [Skip] values.
//
// [Corpus.Select] returns only the cases that CI proved on a minor and profile
// (coverage.yaml). [Corpus.List] returns every case in range, marked verified or not.
//
// # Newer cases
//
// The schema is closed. When a case fails it, the loader sorts each failure:
//
//   - an unknown field, an unknown value of a closed enum, or an unknown
//     schemaVersion is "unknown to this loader": a newer loader may accept it;
//   - anything else (a missing field, a wrong type, a pattern or range failure,
//     or a value v1alpha1 forbids, such as method HEAD) is "invalid".
//
// A case with any unknown failure is skipped with "needs a newer loader" and the
// field names, since a newer schema may relax other rules next to a new field; the
// rest of the load succeeds. Otherwise a failing case is rejected and fails the load,
// as is a case with a forbidden value. An enum failure counts as unknown only when
// the value is a string, so a number where a string is expected stays invalid.
package routeconformance
