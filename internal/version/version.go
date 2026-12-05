// Package version compares addon versions: go-gdpackage-spec's rules (SPEC.md section 7),
// stable release suffix aliases included.
package version

import gdpspec "github.com/brohd11/go-gdpackage-spec"

// Compare returns -1, 0, or 1 and whether both versions are comparable.
// Stable release suffixes compare equal to bare versions; build metadata does not
// affect precedence.
func Compare(a, b string) (order int, ok bool) { return gdpspec.CompareVersions(a, b) }

// IsValid reports whether v is a supported semantic version.
func IsValid(v string) bool { return gdpspec.IsVersion(v) }

// IsPrerelease reports whether v is a valid semantic prerelease tag, excluding
// stable release aliases.
func IsPrerelease(v string) bool { return gdpspec.IsPrerelease(v) }
