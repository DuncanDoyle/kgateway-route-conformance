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
// Coverage is joined to cases by name, patch and profile only. For [Load], the
// embedded corpus and its coverage are the snapshot CI verified for this module
// version. For [LoadFS], coverage.yaml is the caller's attestation: it is only
// valid for an unmodified snapshot of the same tag, since an edited case keeps
// its name and still reads as verified.
//
// # Newer cases
//
// The schema is closed, except the settings and header maps. When a case fails
// it, the loader sorts each failure:
//
//   - an unknown field, an unknown string value of a closed enum, or an unknown
//     schemaVersion is "unknown to this loader": a newer loader may accept it;
//     so is a well-formed KGW_* settings key outside the allow-list, and a
//     well-formed creationOrder entry of a kind this loader does not order;
//   - anything else (a missing field, a wrong type, a pattern or range failure,
//     or a value v1alpha1 forbids, such as method HEAD) is "invalid".
//
// A case is skipped with "needs a newer loader" and the field names only when
// every invalid failure is at or under an unknown field or value, and the
// settings checks (design check 9) found no rejection: schema errors and check 9
// win over every skip. An unknown schemaVersion is the exception: it skips the
// case whatever other failures it has, since a newer version may change any
// rule. Otherwise a failing case is rejected and fails the load; the rest of a
// load with skips succeeds.
package routeconformance
