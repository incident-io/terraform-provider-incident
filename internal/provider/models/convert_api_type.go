package models

import "encoding/json"

// ConvertAPIType converts between two API types that have the same JSON shape, such as
// the v2 and v3 versions of the incident-engine types. Model logic written against the
// v2 client types can then serve v3 too, rather than being duplicated for each version.
//
// It round-trips through JSON, so a field only one type has is dropped, and a caller
// converting types that differ sets that field itself. On a mismatch it can't decode,
// it returns the zero value.
//
// The engine types are safe to convert: the only difference between versions is a
// response-only `label` on v2 param binding values, which the models never read.
func ConvertAPIType[Out any](in any) Out {
	var out Out
	raw, err := json.Marshal(in)
	if err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}
