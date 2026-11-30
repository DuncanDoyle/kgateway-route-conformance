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
// The schema is closed, except the settings and header maps. When a case fails
// it, the loader sorts each failure:
//
//   - an unknown field, an unknown string value of a closed enum, or an unknown
//     schemaVersion is "unknown to this loader": a newer loader may accept it;
//     so is a well-formed KGW_* settings key outside the allow-list;
//   - anything else (a missing field, a wrong type, a pattern or range failure,
//     or a value v1alpha1 forbids, such as method HEAD) is "invalid".
//
// A case is skipped with "needs a newer loader" and the field names only when
// every invalid failure is at or under an unknown field or value. An unknown
// schemaVersion is the exception: it skips the case whatever other failures it
// has, since a newer version may change any rule. An unknown settings key skips
// the case only after the settings checks found no rejection. Otherwise a failing
// case is rejected and fails the load; the rest of a load with skips succeeds.
package routeconformance
