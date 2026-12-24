package pycompat

// This file is a faithful Go port of textual/features.py.
//
// Python represents feature flags as a frozenset of strings. The Go set type
// used throughout this port is `map[FeatureFlag]struct{}`.

import "strings"

// FeatureFlag is a feature flag name (Python's FeatureFlag Literal).
type FeatureFlag string

// Feature flag values.
const (
	FeatureFlagDevtools FeatureFlag = "devtools"
	FeatureFlagDebug    FeatureFlag = "debug"
	FeatureFlagHeadless FeatureFlag = "headless"
)

// Features is the set of all known feature flags (Python's FEATURES).
var Features = map[FeatureFlag]struct{}{
	FeatureFlagDevtools: {},
	FeatureFlagDebug:    {},
	FeatureFlagHeadless: {},
}

// ParseFeatures parses the features environment variable.
//
// features is a comma separated string of feature flags. The result is a set
// (frozenset in Python) of known features: entries are stripped of
// surrounding whitespace, lowercased, empty entries are ignored, and unknown
// flags are discarded.
func ParseFeatures(features string) map[FeatureFlag]struct{} {
	result := make(map[FeatureFlag]struct{})
	for _, feature := range strings.Split(features, ",") {
		feature = strings.TrimSpace(feature)
		if feature == "" {
			continue
		}
		flag := FeatureFlag(strings.ToLower(feature))
		if _, known := Features[flag]; known {
			result[flag] = struct{}{}
		}
	}
	return result
}
