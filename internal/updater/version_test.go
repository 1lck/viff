package updater

import (
	"slices"
	"testing"
)

func TestParseVersionRejectsInvalidTags(t *testing.T) {
	for _, text := range []string{
		"",
		"v",
		"dev",
		"v1",
		"v1.2",
		"v1.2.x",
		"v1.2.3-",
		"v1.2.3- bad",
		"v1.2.3-alpha_1",
		"v1.2.3-alpha..1",
		// Leading zeros in MAJOR, MINOR, PATCH, or numeric prerelease identifiers.
		"v01.2.3",
		"01.2.3",
		"v00.2.3",
		"v1.02.3",
		"v1.00.3",
		"v1.2.03",
		"v1.2.00",
		"v1.0.0-01",
		"v1.0.0-00",
		"v1.0.0-alpha.01",
		"v1.0.0-01.alpha",
		"v1.0.0-0000000000000000000000001",
		"v1.2.3-01+build",
		// Empty or malformed build metadata after '+'.
		"v1.2.3+",
		"v1.2.3-alpha+",
		"v1.2.3-+build",
		"v1.2.3+.",
		"v1.2.3+a..b",
		"v1.2.3+.a",
		"v1.2.3+a.",
		"v1.2.3+bad!meta",
		"v1.2.3+build 1",
		"v1.2.3+build_1",
		"v1.2.3+a+b",
		"v1.2.3+α",
	} {
		if _, err := parseVersion(text); err == nil {
			t.Errorf("parseVersion(%q) accepted an invalid version", text)
		}
	}
}

func TestParseVersionAcceptsReleasedForms(t *testing.T) {
	cases := map[string]semver{
		"v1.2.3":                      {major: 1, minor: 2, patch: 3},
		"1.2.3":                       {major: 1, minor: 2, patch: 3},
		"v0.0.0":                      {major: 0, minor: 0, patch: 0},
		"v0.0.0-0":                    {major: 0, minor: 0, patch: 0, pre: []string{"0"}},
		"v1.2.3-0+build":              {major: 1, minor: 2, patch: 3, pre: []string{"0"}},
		"v0.1.0-alpha.2":              {major: 0, minor: 1, patch: 0, pre: []string{"alpha", "2"}},
		"v1.0.0-alpha.0":              {major: 1, minor: 0, patch: 0, pre: []string{"alpha", "0"}},
		"v1.0.0-01a":                  {major: 1, minor: 0, patch: 0, pre: []string{"01a"}},
		"v1.0.0-00-beta":              {major: 1, minor: 0, patch: 0, pre: []string{"00-beta"}},
		"v1.0.0-alpha+001":            {major: 1, minor: 0, patch: 0, pre: []string{"alpha"}},
		"v1.0.0-beta+exp.sha.5114f85": {major: 1, minor: 0, patch: 0, pre: []string{"beta"}},
		"v1.2.3+build-1":              {major: 1, minor: 2, patch: 3},
		"v2.0.0+build.17":             {major: 2, minor: 0, patch: 0},
		"v2.0.0+00.01":                {major: 2, minor: 0, patch: 0},
	}
	for text, want := range cases {
		got, err := parseVersion(text)
		if err != nil {
			t.Fatalf("parseVersion(%q): %v", text, err)
		}
		if got.major != want.major || got.minor != want.minor || got.patch != want.patch || !slices.Equal(got.pre, want.pre) {
			t.Errorf("parseVersion(%q) = %+v, want %+v", text, got, want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.2.3", "v1.2.3", 0},
		{"v1.2.3", "v1.2.4", -1},
		{"v1.3.0", "v1.2.9", 1},
		{"v2.0.0", "v1.99.99", 1},
		{"v1.0.0-alpha", "v1.0.0", -1},
		{"v1.0.0-alpha", "v1.0.0-alpha.1", -1},
		{"v1.0.0-alpha.2", "v1.0.0-alpha.10", -1},
		{"v1.0.0-alpha.1", "v1.0.0-beta", -1},
		{"v1.0.0-beta.2", "v1.0.0-beta.11", -1},
		{"v1.0.0-rc.1", "v1.0.0", -1},
		{"v1.0.0-0", "v1.0.0-01a", -1},
		{"v1.0.0-alpha+meta", "v1.0.0-alpha+other", 0},
		{"v1.0.0-alpha+001", "v1.0.0-alpha+002", 0},
		{"v1.0.0+build.1", "v1.0.0", 0},
		{"v0.1.0-alpha.2", "v0.1.0-alpha.10", -1},
	}
	for _, tc := range cases {
		got, err := compareVersions(tc.a, tc.b)
		if err != nil {
			t.Fatalf("compareVersions(%q, %q): %v", tc.a, tc.b, err)
		}
		if got != tc.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestIsPrerelease(t *testing.T) {
	for text, want := range map[string]bool{
		"v0.1.0":           false,
		"v0.1.0-alpha.1":   true,
		"v1.0.0-alpha+001": true,
		"v1.0.0-01a":       true,
		"v1.0.0-01":        false,
		"v1.0.0-alpha+":    false,
		"v1.2.3+build-1":   false,
		"0.1.0":            false,
		"dev":              false,
		"":                 false,
	} {
		if got := isPrerelease(text); got != want {
			t.Errorf("isPrerelease(%q) = %v, want %v", text, got, want)
		}
	}
}
