package version

import "testing"

func TestCompare(t *testing.T) {
	for _, tc := range []struct {
		a, b  string
		order int
		ok    bool
	}{
		{"v0.1.1-beta2", "v0.1.1", -1, true},
		{"1.10.0", "1.9.0", 1, true},
		{"1.0.0-beta.10", "1.0.0-beta.2", 1, true},
		{"1.0.0-beta10", "1.0.0-beta2", -1, true}, // SemVer identifiers, not natural sort.
		{"1.0.0-2", "1.0.0-alpha", -1, true},
		{"1.0.0-beta", "1.0.0-beta.1", -1, true},
		{"v1.2.3+one", "1.2.3+two", 0, true},
		{" V1.2 ", "1.2.0", 0, true},
		{"1", "1.0.0", 0, true},
		{"1-beta", "1.0.0-beta", 0, true},
		{"1.2-rc.1+build", "1.2.0-rc.1", 0, true},
		{"1.2.3-stable", "1.2.3", 0, true},
		{"1.2.3-release", "1.2.3-stable", 0, true},
		{"1.2.3-Final+one", "1.2.3+two", 0, true},
		{" V1.2-GA ", "1.2.0", 0, true},
		{"1-stable", "1.0.0", 0, true},
		{"1.2.3-stable", "1.2.3-rc.1", 1, true},
		{"1.2.3-release", "1.2.3-beta", 1, true},
		{"1.2.3-final", "1.2.4-beta", -1, true},
		{"999999999999999999999.0.0", "2.0.0", 1, true},
		{"2024-01-02", "1.0.0", 0, false},
		{"1.2.3.4", "1.2.3", 0, false},
		{"1.02.3", "1.2.3", 0, false},
		{"1.0.0-beta.01", "1.0.0", 0, false},
		{"1.0.0-", "1.0.0", 0, false},
		{"1.0.0+", "1.0.0", 0, false},
		{"1.02.3-stable", "1.2.3", 0, false},
		{"1.0.0-stable+", "1.0.0", 0, false},
		{"release-final", "1.0.0", 0, false},
		{"", "1.0.0", 0, false},
	} {
		t.Run(tc.a+"_vs_"+tc.b, func(t *testing.T) {
			if order, ok := Compare(tc.a, tc.b); order != tc.order || ok != tc.ok {
				t.Fatalf("Compare = (%d, %v), want (%d, %v)", order, ok, tc.order, tc.ok)
			}
			if order, ok := Compare(tc.b, tc.a); order != -tc.order || ok != tc.ok {
				t.Fatalf("reverse Compare = (%d, %v)", order, ok)
			}
		})
	}
}

func TestVersionClassification(t *testing.T) {
	for _, tc := range []struct {
		tag        string
		valid, pre bool
	}{
		{"1.2.3", true, false},
		{"1.2.3-stable", true, false},
		{"1.2.3-release", true, false},
		{"1.2.3-final", true, false},
		{"1.2.3-ga", true, false},
		{" V1.2-StAbLe+build.1 ", true, false},
		{"1-RELEASE", true, false},
		{"1.2-FINAL", true, false},
		{"v1.2.3-GA+build", true, false},
		{"1.2.3-stable-beta", true, true},
		{"1.2.3-stable.1", true, true},
		{"1.2.3-beta-stable", true, true},
		{"1.2.3-release.1", true, true},
		{"1.2.3-final1", true, true},
		{"1.2.3-ga-preview", true, true},
		{"1.2.3-custom", true, true},
		{"1.2.3-rc.1+stable", true, true},
		{"1.2.3+beta", true, false},
		{"1.02.3-stable", false, false},
		{"1.2.3-stable+", false, false},
		{"1.2.3-stable..1", false, false},
		{"release-final", false, false},
		{"2024-01-02", false, false},
	} {
		t.Run(tc.tag, func(t *testing.T) {
			if valid, pre := IsValid(tc.tag), IsPrerelease(tc.tag); valid != tc.valid || pre != tc.pre {
				t.Fatalf("IsValid, IsPrerelease = %v, %v; want %v, %v", valid, pre, tc.valid, tc.pre)
			}
		})
	}
}
