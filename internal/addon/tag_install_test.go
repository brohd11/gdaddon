package addon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brohd11/gdaddon/internal/archive"
	"github.com/brohd11/gdaddon/internal/source"
)

type tagTransport func(*http.Request) (*http.Response, error)

func (f tagTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Serve source archives with a synthetic wrapper and namespaced version.cfg
// libraries. Unexpected requests fail, including any attempt to clone a repo.
func tagInstallHTTP(t *testing.T) (map[string][]byte, map[string]int) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("GITHUB_TOKEN", "test-token")
	bodies, calls := map[string][]byte{}, map[string]int{}
	orig := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = orig })
	http.DefaultClient.Transport = tagTransport(func(r *http.Request) (*http.Response, error) {
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		calls[r.URL.Path]++
		body, ok := bodies[r.URL.Path]
		if !ok {
			return nil, fmt.Errorf("unexpected request: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	return bodies, calls
}

func publishSource(t *testing.T, bodies map[string][]byte, repo, requires string) string {
	t.Helper()
	bodies["/repos/u/"+repo+"/releases"] = []byte(`[]`)
	bodies["/repos/u/"+repo+"/tags"] = []byte(`[{"name":"v1.0.0"}]`)
	path := "/u/" + repo + "/archive/refs/tags/v1.0.0.zip"
	bodies[path] = buildZip(t, map[string]string{
		repo + "-1.0.0/addons/libs/" + repo + "/version.cfg": "[plugin]\nversion=\"1.0.0\"\nrequire=" + requires + "\n",
		repo + "-1.0.0/addons/libs/" + repo + "/library.gd":  "extends RefCounted\n",
	})
	return "https://github.com" + path
}

func TestTagOnlyDependencyInstall(t *testing.T) {
	for _, allow := range []bool{true, false} {
		t.Run(fmt.Sprintf("allow=%v", allow), func(t *testing.T) {
			bodies, calls := tagInstallHTTP(t)
			rootURL := publishSource(t, bodies, "root", `["u/child@v1.0.0"]`)
			publishSource(t, bodies, "child", `["u/leaf@v1.0.0"]`)
			publishSource(t, bodies, "leaf", `[]`)
			project := t.TempDir()
			manifest := writeManifest(t, project, "")
			confirmed := 0
			out, err := InstallOne(context.Background(), InstallOneOpts{
				ManifestPath: manifest, ProjectRoot: project, Deps: true,
				Entry: Addon{Name: "root", URL: rootURL, Tag: "v1.0.0", Kind: KindPackage},
				ConfirmDep: func(req DepRequest) (bool, error) {
					confirmed++
					if !strings.Contains(req.AssetURL, "/archive/refs/tags/v1.0.0.zip") {
						t.Errorf("confirmation URL = %s", req.AssetURL)
					}
					entries, err := Parse(manifest)
					if err != nil {
						t.Fatal(err)
					}
					if _, ok := IndexByRepo(entries)[req.Dep.RepoID]; ok {
						t.Error("dependency recorded before confirmation")
					}
					return allow, nil
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			entries, err := Parse(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if !allow {
				if confirmed != 1 || len(out.Deps) != 0 || len(entries) != 1 {
					t.Fatalf("decline: confirmed=%d, deps=%v, entries=%v", confirmed, out.Deps, entries)
				}
				if calls["/u/child/archive/refs/tags/v1.0.0.zip"] != 0 || calls["/repos/u/leaf/releases"] != 0 {
					t.Fatal("declined subtree was fetched")
				}
				return
			}
			if confirmed != 2 || len(out.Deps) != 2 || len(entries) != 3 {
				t.Fatalf("install: confirmed=%d, deps=%v, entries=%v", confirmed, out.Deps, entries)
			}
			for _, entry := range entries {
				if entry.Tag != "v1.0.0" || entry.Version != "1.0.0" || !strings.HasPrefix(entry.Path, "addons/libs/") {
					t.Errorf("incorrect pin/placement: %+v", entry)
				}
				if _, err := os.Stat(filepath.Join(project, entry.Path, "library.gd")); err != nil {
					t.Error(err)
				}
				if _, err := os.Stat(filepath.Join(project, entry.Path, ".git")); !os.IsNotExist(err) {
					t.Errorf("unexpected git checkout at %s", entry.Path)
				}
			}
		})
	}
}

func TestTagOnlyAddAndOfflineArchive(t *testing.T) {
	bodies, calls := tagInstallHTTP(t)
	url := publishSource(t, bodies, "child", `[]`)
	dep, _ := ParseRepoSpec("u/child@v1.0.0")
	manifest := writeManifest(t, t.TempDir(), "")
	_, added, err := AddDepEntry(context.Background(), manifest, dep, true)
	if err != nil || !added {
		t.Fatalf("add = %v, %v", added, err)
	}
	entries, err := Parse(manifest)
	if err != nil || len(entries) != 1 || entries[0].URL != url || entries[0].Tag != dep.Tag || !entries[0].Dependency {
		t.Fatalf("entries=%+v, err=%v", entries, err)
	}
	if calls["/u/child/archive/refs/tags/v1.0.0.zip"] != 0 {
		t.Fatal("add-only downloaded the ZIP")
	}

	rel, err := source.ResolveTag(context.Background(), dep.RepoURL, dep.Tag)
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.Archive(context.Background(), dep.RepoID, rel.Tag, rel.Assets[0]); err != nil {
		t.Fatal(err)
	}
	clear(calls)
	for key := range bodies {
		delete(bodies, key)
	}
	dead, cancel := context.WithCancel(context.Background())
	cancel()
	_, asset, err := ResolveDepAsset(dead, dep)
	if err != nil || !filepath.IsAbs(asset.URL) {
		t.Fatalf("offline asset = %+v, err=%v", asset, err)
	}
	project := t.TempDir()
	res, err := Install(context.Background(), Addon{Name: "child", URL: asset.URL, Tag: dep.Tag}, project, func(string, ...any) {})
	if err != nil || res.Path != "addons/libs/child" {
		t.Fatalf("offline install = %+v, err=%v", res, err)
	}
	if len(calls) != 0 {
		t.Fatal("offline install attempted network")
	}
}

func TestDependencyResolutionErrors(t *testing.T) {
	for _, mode := range []string{"missing tag", "no tags", "network", "ambiguous upload"} {
		t.Run(mode, func(t *testing.T) {
			bodies, _ := tagInstallHTTP(t)
			bodies["/repos/u/child/tags"] = []byte(`[{"name":"v1.0.0"}]`)
			dep, _ := ParseRepoSpec("u/child@v2.0.0")
			want := "no Git tag named v2.0.0"
			var cause error = source.ErrNoSuchTag
			switch mode {
			case "no tags":
				bodies["/repos/u/child/tags"] = []byte(`[]`)
			case "network":
				cause = errors.New("network unavailable")
				want = cause.Error()
				http.DefaultClient.Transport = tagTransport(func(*http.Request) (*http.Response, error) {
					return nil, cause
				})
			case "ambiguous upload":
				publishExt(bodies, "child", "linux.zip", "windows.zip")
				dep, _ = ParseRepoSpec("u/child/release@v1.0.0")
				want, cause = "ships 2 assets", nil
			}
			_, _, err := ResolveDepAsset(context.Background(), dep)
			if err == nil || !strings.Contains(err.Error(), want) || (cause != nil && !errors.Is(err, cause)) {
				t.Fatalf("resolution error = %v, want %q (cause %v)", err, want, cause)
			}
			if mode == "network" && errors.Is(err, source.ErrNoSuchTag) {
				t.Fatal("network failure reported as a missing tag")
			}
			manifest := writeManifest(t, t.TempDir(), "")
			before, err := os.ReadFile(manifest)
			if err != nil {
				t.Fatal(err)
			}
			_, added, err := AddDepEntry(context.Background(), manifest, dep, true)
			if added || err == nil || !strings.Contains(err.Error(), dep.RepoID) || !strings.Contains(err.Error(), want) {
				t.Fatalf("add = %v, %v; want dependency and resolution error", added, err)
			}
			after, err := os.ReadFile(manifest)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("failed resolution changed the manifest: %v", err)
			}
		})
	}
}

func TestDependencyInstallReportsMissingTagAndContinues(t *testing.T) {
	bodies, _ := tagInstallHTTP(t)
	publishSource(t, bodies, "good", `[]`)
	bodies["/repos/u/missing/tags"] = []byte(`[]`)
	project := t.TempDir()
	manifest := writeManifest(t, project, "root:\n  url: https://github.com/u/root\n  path: addons/root\n")
	dir := filepath.Join(project, "addons", "root")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.cfg"), []byte("[plugin]\nrequire=[\"u/missing@v2.0.0\",\"u/good@v1.0.0\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var lines []string
	report := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	added, err := importDeps(context.Background(), manifest, project, nil, map[string]bool{}, report)
	if err != nil || added != 1 {
		t.Fatalf("import = %d, %v; want the good dependency added", added, err)
	}
	want := "Skipping github.com/u/missing: no Git tag named v2.0.0"
	if !strings.Contains(strings.Join(lines, "\n"), want) {
		t.Fatalf("missing diagnostic in %v", lines)
	}
	lines = nil
	dep, _ := ParseRepoSpec("u/missing@v2.0.0")
	if _, _, ok, err := ensureDep(context.Background(), manifest, dep, "root", project, nil, report); ok || err != nil {
		t.Fatalf("ensure missing dep = %v, %v", ok, err)
	}
	if !strings.Contains(strings.Join(lines, "\n"), want) {
		t.Fatalf("targeted install missing diagnostic in %v", lines)
	}
	entries, err := Parse(manifest)
	if err != nil || len(entries) != 2 || IndexByRepo(entries)[dep.RepoID].Name != "" {
		t.Fatalf("unexpected manifest after missing tag: %+v, %v", entries, err)
	}
}

// TestUnpublishedTagsOnlyUpdateSourceInstalls: `latest` stays the newest published
// release, but an entry installed from a tag's source follows newer unreleased tags.
func TestUnpublishedTagsOnlyUpdateSourceInstalls(t *testing.T) {
	bodies, calls := tagInstallHTTP(t)
	publishSource(t, bodies, "child", `[]`)
	bodies["/repos/u/child/releases"] = []byte(`[{"tag_name":"v1.0.0"}]`)
	bodies["/repos/u/child/tags"] = []byte(`[{"name":"v2.0.0"},{"name":"v1.0.0"}]`)
	rel, err := ResolveVersion(context.Background(), Dependency{RepoURL: "https://github.com/u/child"})
	if err != nil || rel.Tag != "v1.0.0" {
		t.Fatalf("latest=%+v, err=%v", rel, err)
	}
	if calls["/repos/u/child/tags"] != 0 {
		t.Fatal("latest fetched unpublished tags")
	}
	for tag, want := range map[string]UpdateState{"v1.0.0": UpdateAvailable, "v2.0.0": UpdateCurrent} {
		info := CheckUpdate(context.Background(), Addon{URL: "https://github.com/u/child/archive/refs/tags/" + tag + ".zip", Tag: tag})
		if info.State != want || info.LatestTag != "v2.0.0" {
			t.Errorf("update for %s = %+v, want %v", tag, info, want)
		}
	}
}

// TestLatestIsResolvedNotRecorded pins the reserved `@latest` word's contract: it names
// the newest published non-prerelease, is resolved when the entry is recorded, and the
// manifest ends up holding that concrete tag. Storing the word itself would be a pin that
// pins nothing — and would silently re-point the entry on the next resolve.
//
// It also covers the reason `latest` has to be reserved rather than looked up: this repo
// really does publish a tag called "latest", and the word must not match it.
func TestLatestIsResolvedNotRecorded(t *testing.T) {
	bodies, calls := tagInstallHTTP(t)
	publishSource(t, bodies, "child", `[]`)
	bodies["/repos/u/child/releases"] = []byte(`[{"tag_name":"v2.0.0"},{"tag_name":"v1.0.0"}]`)
	bodies["/repos/u/child/tags"] = []byte(`[{"name":"latest"},{"name":"v2.0.0"},{"name":"v1.0.0"}]`)

	dep, ok := ParseRepoSpec("u/child@latest")
	if !ok || dep.Tag != LatestTag || !dep.WantsLatest() {
		t.Fatalf("spec = %+v, ok=%v; want the word carried through parsing", dep, ok)
	}

	resolved, _, err := ResolveDepAsset(context.Background(), dep)
	if err != nil || resolved.Tag != "v2.0.0" {
		t.Fatalf("ResolveDepAsset tag = %q (err=%v), want the newest release v2.0.0", resolved.Tag, err)
	}
	if calls["/repos/u/child/tags"] != 0 {
		t.Error("`latest` was looked up as a literal tag instead of resolving the newest release")
	}

	manifest := writeManifest(t, t.TempDir(), "")
	entry, added, err := AddDepEntry(context.Background(), manifest, dep, true)
	if err != nil || !added {
		t.Fatalf("add = %v, %v", added, err)
	}
	if entry.Tag != "v2.0.0" {
		t.Errorf("recorded tag = %q, want the resolved v2.0.0, never %q", entry.Tag, LatestTag)
	}
	entries, err := Parse(manifest)
	if err != nil || len(entries) != 1 || entries[0].Tag != "v2.0.0" {
		t.Fatalf("manifest entries = %+v, err=%v", entries, err)
	}
}
