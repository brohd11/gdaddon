package addon

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/brohd11/gdaddon/internal/source"
)

func TestLatestReleaseSemantic(t *testing.T) {
	for _, tc := range []struct {
		name     string
		releases []source.Release
		want     string
	}{
		{"misflagged beta", []source.Release{{Tag: "v0.1.1-beta2"}, {Tag: "v0.1.1"}}, "v0.1.1"},
		{"unordered stable", []source.Release{{Tag: "v1.9.0"}, {Tag: "v2.0.0-beta"}, {Tag: "v1.10.0"}}, "v1.10.0"},
		{"provider prerelease", []source.Release{{Tag: "v2.0.0", Prerelease: true}, {Tag: "v1.0.0"}}, "v1.0.0"},
		{"stable suffix", []source.Release{{Tag: "v1.0.0"}, {Tag: "v2.0.0-stable"}, {Tag: "v3.0.0-beta"}}, "v2.0.0-stable"},
		{"release suffix", []source.Release{{Tag: "v1.0.0"}, {Tag: "v2.0.0-release"}}, "v2.0.0-release"},
		{"final suffix", []source.Release{{Tag: "v1.0.0"}, {Tag: "v2.0.0-FINAL"}}, "v2.0.0-FINAL"},
		{"ga suffix", []source.Release{{Tag: "v1.0.0"}, {Tag: "v2.0.0-ga"}}, "v2.0.0-ga"},
		{"provider overrides stable suffix", []source.Release{{Tag: "v2.0.0-stable", Prerelease: true}, {Tag: "v1.0.0"}}, "v1.0.0"},
		{"suffix tie", []source.Release{{Tag: "v1.0.0-stable"}, {Tag: "v1.0.0"}, {Tag: "v1.0.0-release"}}, "v1.0.0-stable"},
		{"only beta", []source.Release{{Tag: "v1.0.0-beta.2"}, {Tag: "v1.0.0-beta.10"}}, "v1.0.0-beta.10"},
		{"mixed tags", []source.Release{{Tag: "release-final"}, {Tag: "v1.0.0"}}, "v1.0.0"},
		{"unknown stable before beta", []source.Release{{Tag: "v1.0.0-beta"}, {Tag: "release-final"}}, "release-final"},
		{"unknown fallback", []source.Release{{Tag: "release-final"}, {Tag: "2024-01-02"}}, "release-final"},
		{"equal precedence", []source.Release{{Tag: "v1.0.0+first"}, {Tag: "v1.0.0+second"}}, "v1.0.0+first"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rel, ok := LatestRelease(tc.releases)
			if !ok || rel.Tag != tc.want {
				t.Fatalf("got %q, %v; want %q", rel.Tag, ok, tc.want)
			}
		})
	}
}

func TestSemanticUpdateDecisions(t *testing.T) {
	const repo = "https://github.com/u/r"
	assetURL := func(tag string) string { return repo + "/releases/download/" + tag + "/addon.zip" }
	for _, tc := range []struct {
		name                                  string
		tags                                  []string
		installed, manifestTag, pluginVersion string
		bare                                  bool
		want                                  UpdateState
		latest                                string
	}{
		{"stable never downgraded", []string{"v0.1.1-beta2", "v0.1.1"}, "v0.1.1", "", "", false, UpdateCurrent, "v0.1.1"},
		{"beta to stable", []string{"v0.1.1-beta2", "v0.1.1"}, "v0.1.1-beta2", "v9.0.0", "", false, UpdateAvailable, "v0.1.1"},
		{"future beta not downgraded", []string{"v2.0.0-beta", "v1.0.0"}, "v2.0.0-beta", "", "", false, UpdateCurrent, "v1.0.0"},
		{"newer unlisted install", []string{"v1.0.0"}, "v2.0.0", "v2.0.0", "", false, UpdateCurrent, "v1.0.0"},
		{"beta only upgrade", []string{"v1.0.0-beta.2", "v1.0.0-beta.10"}, "v1.0.0-beta.2", "", "", false, UpdateAvailable, "v1.0.0-beta.10"},
		{"build metadata equal", []string{"v1.0.0+one", "v1.0.0+two"}, "v1.0.0+two", "", "", false, UpdateCurrent, "v1.0.0+one"},
		{"stable suffix upgrade", []string{"v1.0.0", "v1.1.0-stable"}, "v1.0.0", "", "", false, UpdateAvailable, "v1.1.0-stable"},
		{"beta to release suffix", []string{"v1.0.0-beta", "v1.0.0-release"}, "v1.0.0-beta", "", "", false, UpdateAvailable, "v1.0.0-release"},
		{"stable suffix equals bare", []string{"v1.0.0", "v1.0.0-stable"}, "v1.0.0-stable", "", "", false, UpdateCurrent, "v1.0.0"},
		{"bare equals final suffix", []string{"v1.0.0-FINAL", "v1.0.0"}, "v1.0.0", "", "", false, UpdateCurrent, "v1.0.0-FINAL"},
		{"matched unknown ignores stale tag", []string{"v1.0.0", "release-final"}, "release-final", "v0.1.0", "", false, UpdateUnknown, ""},
		{"unknown candidate", []string{"release-final", "release-old"}, "release-old", "", "", false, UpdateUnknown, ""},
		{"exact unknown current", []string{"release-final"}, "release-final", "", "", false, UpdateCurrent, "release-final"},
		{"bare beta to stable", []string{"v0.1.1"}, "", "v0.1.1-beta2", "", true, UpdateAvailable, "v0.1.1"},
		{"plugin fallback", []string{"v0.1.1"}, "", "", "0.1.1-beta2", true, UpdateAvailable, "v0.1.1"},
		{"bad tag stays unknown", []string{"v1.0.0"}, "", "release-old", "0.1.0", true, UpdateUnknown, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bodies, _ := tagInstallHTTP(t)
			var releases []map[string]any
			for _, tag := range tc.tags {
				releases = append(releases, map[string]any{"tag_name": tag, "prerelease": false, "assets": []map[string]string{{"name": "addon.zip", "browser_download_url": assetURL(tag)}}})
			}
			body, err := json.Marshal(releases)
			if err != nil {
				t.Fatal(err)
			}
			bodies["/repos/u/r/releases"] = body
			a := Addon{URL: assetURL(tc.installed), Tag: tc.manifestTag, Version: tc.pluginVersion}
			if tc.bare {
				a.URL = repo
			}
			info := CheckUpdate(context.Background(), a)
			if info.State != tc.want || info.LatestTag != tc.latest {
				t.Fatalf("check = %+v, want %v (%s)", info, tc.want, tc.latest)
			}
			plan, resolution := ResolveUpdate(context.Background(), a, tc.pluginVersion)
			if tc.want == UpdateAvailable {
				if resolution != ResolvePlan || plan.NewTag != tc.latest || plan.Asset.URL != assetURL(tc.latest) {
					t.Fatalf("plan=%+v, resolution=%v", plan, resolution)
				}
			} else if resolution != ResolveNone {
				t.Fatalf("unexpected plan=%+v, resolution=%v", plan, resolution)
			}
		})
	}
}

func TestBetaDoesNotSatisfyStableDependency(t *testing.T) {
	d := Dependency{Tag: "v0.1.1"}
	if satisfied, verified := d.SatisfiedByTag("v0.1.1-beta2"); satisfied || !verified {
		t.Fatalf("satisfied=%v verified=%v", satisfied, verified)
	}
}

func TestStableSuffixDependency(t *testing.T) {
	for _, tag := range []string{"v1.2.3-stable", "v1.2.3-release", "v1.2.3-FINAL", "v1.2.3-Ga+build"} {
		t.Run(tag, func(t *testing.T) {
			for _, pair := range [][2]string{{tag, "v1.2.3"}, {"v1.2.3", tag}} {
				if satisfied, verified := (Dependency{Tag: pair[1]}).SatisfiedByTag(pair[0]); !satisfied || !verified {
					t.Fatalf("installed=%q required=%q: satisfied=%v verified=%v", pair[0], pair[1], satisfied, verified)
				}
			}
			if satisfied, verified := (Dependency{Tag: tag}).SatisfiedByTag("v1.2.3-beta"); satisfied || !verified {
				t.Fatalf("beta satisfies %q: satisfied=%v verified=%v", tag, satisfied, verified)
			}
		})
	}
}

func TestUpdatesUseCompleteReleaseListing(t *testing.T) {
	for _, failure := range []string{"", "error", "cycle"} {
		t.Run("second page "+failure, func(t *testing.T) {
			tagInstallHTTP(t)
			http.DefaultClient.Transport = tagTransport(func(r *http.Request) (*http.Response, error) {
				header := make(http.Header)
				body := `[{"tag_name":"v1.9.0"}]`
				switch r.URL.Path {
				case "/repos/u/r/releases":
					header.Set("Link", `</page2>; rel="next"`)
				case "/repos/u/r/tags":
					body = `[]`
				case "/page2":
					if failure == "error" {
						return nil, fmt.Errorf("page fetch failed")
					}
					if failure == "cycle" {
						header.Set("Link", `</page2>; rel="next"`)
					}
					body = `[{"tag_name":"v1.10.0"}]`
				default:
					t.Fatalf("unexpected request %s", r.URL)
				}
				return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			a := Addon{URL: "https://github.com/u/r/archive/refs/tags/v1.9.0.zip", Tag: "v1.9.0"}
			info := CheckUpdate(context.Background(), a)
			plan, res := ResolveUpdate(context.Background(), a, a.Tag)
			if failure != "" {
				if info.State != UpdateUnknown || res != ResolveNone {
					t.Fatalf("info=%+v plan=%+v res=%v", info, plan, res)
				}
			} else if info.State != UpdateAvailable || info.LatestTag != "v1.10.0" || res != ResolvePlan || plan.NewTag != "v1.10.0" {
				t.Fatalf("info=%+v plan=%+v res=%v", info, plan, res)
			}
		})
	}
}

func TestUpdateExclusionsApplyToPlans(t *testing.T) {
	for _, a := range []Addon{
		{Kind: KindClone}, {Kind: KindSubmodule}, {Commit: "abc123"}, {Lock: true},
	} {
		t.Run(fmt.Sprintf("%+v", a), func(t *testing.T) {
			_, calls := tagInstallHTTP(t)
			a.URL = "https://github.com/u/r"
			a.Tag = "v1.0.0"
			want := UpdateUnknown
			if a.Lock {
				want = UpdateLocked
			}
			if info := CheckUpdate(context.Background(), a); info.State != want {
				t.Fatalf("check=%+v", info)
			}
			if plan, res := ResolveUpdate(context.Background(), a, a.Tag); res != ResolveNone {
				t.Fatalf("plan=%+v res=%v", plan, res)
			}
			if len(calls) != 0 {
				t.Fatalf("unexpected network requests=%v", calls)
			}
		})
	}
}

func TestSourceInstallsFollowTags(t *testing.T) {
	const gh = "https://github.com/u/r"
	src := func(tag string) string { return gh + "/archive/refs/tags/" + tag + ".zip" }
	upload := func(tag string) string { return gh + "/releases/download/" + tag + "/addon.zip" }
	for _, tc := range []struct {
		name     string
		url      string
		releases string
		tags     string // "" = tag listing fails
		want     UpdateState
		latest   string
		planURL  string
	}{
		{"tag-only newer tag", src("v0.1.0"), `[]`, `[{"name":"v0.2.0"},{"name":"v0.1.0"}]`, UpdateAvailable, "v0.2.0", src("v0.2.0")},
		{"tag-only on newest", src("v0.2.0"), `[]`, `[{"name":"v0.2.0"},{"name":"v0.1.0"}]`, UpdateCurrent, "v0.2.0", ""},
		{"release source sees newer tag", src("v1.0.0"),
			`[{"tag_name":"v1.0.0","assets":[{"name":"addon.zip","browser_download_url":"` + upload("v1.0.0") + `"}]}]`,
			`[{"name":"v1.1.0"},{"name":"v1.0.0"}]`, UpdateAvailable, "v1.1.0", src("v1.1.0")},
		{"prerelease flag kept", src("v1.0.0"),
			`[{"tag_name":"v2.0.0","prerelease":true},{"tag_name":"v1.0.0"}]`,
			`[{"name":"v2.0.0"},{"name":"v1.0.0"}]`, UpdateCurrent, "v1.0.0", ""},
		{"uploaded asset ignores tags", upload("v1.0.0"),
			`[{"tag_name":"v1.0.0","assets":[{"name":"addon.zip","browser_download_url":"` + upload("v1.0.0") + `"}]}]`,
			`[{"name":"v1.1.0"},{"name":"v1.0.0"}]`, UpdateCurrent, "v1.0.0", ""},
		{"tag fetch fails", src("v0.1.0"), `[]`, "", UpdateUnknown, "", ""},
		{"github branch archive", gh + "/archive/refs/heads/main.zip", `[]`, `[{"name":"v0.2.0"}]`, UpdateUnknown, "", ""},
		{"codeberg branch archive", "https://codeberg.org/u/r/archive/main.zip", `[]`, `[{"name":"v0.2.0"}]`, UpdateUnknown, "", ""},
		{"codeberg tag source", "https://codeberg.org/u/r/archive/v0.1.0.zip", `[]`, `[{"name":"v0.2.0"},{"name":"v0.1.0"}]`,
			UpdateAvailable, "v0.2.0", "https://codeberg.org/u/r/archive/v0.2.0.zip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bodies, _ := tagInstallHTTP(t)
			for _, prefix := range []string{"/repos/u/r/", "/api/v1/repos/u/r/"} {
				bodies[prefix+"releases"] = []byte(tc.releases)
				if tc.tags != "" {
					bodies[prefix+"tags"] = []byte(tc.tags)
				}
			}
			a := Addon{URL: tc.url, Version: "0.1.0"}
			info := CheckUpdate(context.Background(), a)
			if info.State != tc.want || info.LatestTag != tc.latest {
				t.Fatalf("check = %+v, want %v (%s)", info, tc.want, tc.latest)
			}
			plan, res := ResolveUpdate(context.Background(), a, a.Version)
			if tc.planURL != "" {
				if res != ResolvePlan || plan.NewTag != tc.latest || plan.Asset.URL != tc.planURL {
					t.Fatalf("plan=%+v res=%v", plan, res)
				}
			} else if res != ResolveNone {
				t.Fatalf("unexpected plan=%+v res=%v", plan, res)
			}
		})
	}
}

// TestLatestUpdate covers the TUI's "Install latest" row: it must resolve the same update
// the check reported, so a tag-source entry gets the newest tag's archive (never a release
// upload) and a release-asset entry ignores unreleased tags.
func TestLatestUpdate(t *testing.T) {
	const gh = "https://github.com/u/r"
	src := func(tag string) string { return gh + "/archive/refs/tags/" + tag + ".zip" }
	upload := func(tag string) string { return gh + "/releases/download/" + tag + "/addon.zip" }
	release := func(tag string) string {
		return `{"tag_name":"` + tag + `","assets":[{"name":"addon.zip","browser_download_url":"` + upload(tag) + `"}]}`
	}
	for _, tc := range []struct {
		name       string
		url        string
		releases   string
		tags       string
		followTags bool
		wantTag    string // "" = no update
		wantURL    string
	}{
		{"tag source, newer tag past a release with an upload", src("v0.3.0"),
			`[` + release("v0.3.0") + `]`, `[{"name":"v0.3.1"},{"name":"v0.3.0"}]`, true, "v0.3.1", src("v0.3.1")},
		{"tag source, tags-only repo", src("v0.3.2"),
			`[]`, `[{"name":"v0.4.0"},{"name":"v0.3.2"}]`, true, "v0.4.0", src("v0.4.0")},
		{"tag source, newer release stays on source", src("v1.0.0"),
			`[` + release("v1.1.0") + `,` + release("v1.0.0") + `]`, `[{"name":"v1.1.0"},{"name":"v1.0.0"}]`, true, "v1.1.0", src("v1.1.0")},
		{"release asset, newer tag only", upload("v1.0.0"),
			`[` + release("v1.0.0") + `]`, `[{"name":"v1.1.0"},{"name":"v1.0.0"}]`, false, "", ""},
		{"release asset, newer release", upload("v1.0.0"),
			`[` + release("v1.1.0") + `,` + release("v1.0.0") + `]`, `[{"name":"v1.1.0"},{"name":"v1.0.0"}]`, false, "v1.1.0", upload("v1.1.0")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bodies, _ := tagInstallHTTP(t)
			bodies["/repos/u/r/releases"] = []byte(tc.releases)
			bodies["/repos/u/r/tags"] = []byte(tc.tags)
			a := Addon{URL: tc.url}
			if got := FollowsTags(a); got != tc.followTags {
				t.Fatalf("FollowsTags = %v, want %v", got, tc.followTags)
			}
			rel, ok := LatestUpdate(context.Background(), a)
			if tc.wantTag == "" {
				if ok {
					t.Fatalf("unexpected update %+v", rel)
				}
				return
			}
			if !ok || rel.Tag != tc.wantTag {
				t.Fatalf("LatestUpdate = %+v, %v; want %s", rel, ok, tc.wantTag)
			}
			asset, ok := UpdateAsset(a, rel)
			if !ok || asset.URL != tc.wantURL {
				t.Fatalf("UpdateAsset = %+v, %v; want %s", asset, ok, tc.wantURL)
			}
		})
	}
}
