package addon

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDependencyList(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []Dependency
	}{
		{"empty", "", nil},
		{"empty brackets", "[]", nil},
		{
			"owner/repo defaults host, quoted + unquoted",
			`["TokisanGames/Terrain3D@v1.0.1", brohd11/godot-plugin-devtools@v0.2.0]`,
			[]Dependency{
				{Host: "github.com", Owner: "TokisanGames", Repo: "Terrain3D", Tag: "v1.0.1", RepoURL: "https://github.com/TokisanGames/Terrain3D", RepoID: "github.com/tokisangames/terrain3d"},
				{Host: "github.com", Owner: "brohd11", Repo: "godot-plugin-devtools", Tag: "v0.2.0", RepoURL: "https://github.com/brohd11/godot-plugin-devtools", RepoID: "github.com/brohd11/godot-plugin-devtools"},
			},
		},
		{
			"explicit host",
			`["codeberg.org/u/Foo@1.2.3"]`,
			[]Dependency{
				{Host: "codeberg.org", Owner: "u", Repo: "Foo", Tag: "1.2.3", RepoURL: "https://codeberg.org/u/Foo", RepoID: "codeberg.org/u/foo"},
			},
		},
		{
			"tagless owner/repo is added version-less",
			`["u/NoTag", "u/Good@v1.0.0"]`,
			[]Dependency{
				{Host: "github.com", Owner: "u", Repo: "NoTag", Tag: "", RepoURL: "https://github.com/u/NoTag", RepoID: "github.com/u/notag"},
				{Host: "github.com", Owner: "u", Repo: "Good", Tag: "v1.0.0", RepoURL: "https://github.com/u/Good", RepoID: "github.com/u/good"},
			},
		},
		{
			"malformed items are skipped",
			`["single-segment", "@v1.0.0", "a/b/c/d@v1"]`,
			nil,
		},
		{
			// PackageExporter drops the prefix, so an old cfg means the same to both tools.
			"legacy clone: is read as source",
			`["clone:u/Live@v1.0.0", "clone:codeberg.org/u/Foo@dev"]`,
			[]Dependency{
				{Host: "github.com", Owner: "u", Repo: "Live", Tag: "v1.0.0", RepoURL: "https://github.com/u/Live", RepoID: "github.com/u/live"},
				{Host: "codeberg.org", Owner: "u", Repo: "Foo", Tag: "dev", RepoURL: "https://codeberg.org/u/Foo", RepoID: "codeberg.org/u/foo"},
			},
		},
		{
			"/source spells out the default, and a trailing slash is tolerated",
			`["u/A/source@v1.0.0", "u/B/@v2.0.0"]`,
			[]Dependency{
				{Host: "github.com", Owner: "u", Repo: "A", Tag: "v1.0.0", RepoURL: "https://github.com/u/A", RepoID: "github.com/u/a"},
				{Host: "github.com", Owner: "u", Repo: "B", Tag: "v2.0.0", RepoURL: "https://github.com/u/B", RepoID: "github.com/u/b"},
			},
		},
		{
			"/release, with an optional asset glob, and on a dotted host",
			`["u/Ext/release@v1.0.0", "u/Lsp/release@v0.2.1:lsp-*.zip", "codeberg.org/u/Foo/release@1.0"]`,
			[]Dependency{
				{Host: "github.com", Owner: "u", Repo: "Ext", Tag: "v1.0.0", Release: true, RepoURL: "https://github.com/u/Ext", RepoID: "github.com/u/ext"},
				{Host: "github.com", Owner: "u", Repo: "Lsp", Tag: "v0.2.1", Release: true, AssetPattern: "lsp-*.zip", RepoURL: "https://github.com/u/Lsp", RepoID: "github.com/u/lsp"},
				{Host: "codeberg.org", Owner: "u", Repo: "Foo", Tag: "1.0", Release: true, RepoURL: "https://codeberg.org/u/Foo", RepoID: "codeberg.org/u/foo"},
			},
		},
		{
			// The word is carried through parsing and resolved when the entry is
			// recorded; nothing here reaches the network.
			"@latest is kept as the reserved word",
			`["u/Fresh@latest"]`,
			[]Dependency{
				{Host: "github.com", Owner: "u", Repo: "Fresh", Tag: "latest", RepoURL: "https://github.com/u/Fresh", RepoID: "github.com/u/fresh"},
			},
		},
		{
			// A clone is an install-time choice (a build can't read a branch), and a glob
			// only picks among a release's uploads, so it needs /release and a tag.
			"kind prefixes, a declared /clone and a misplaced glob are skipped",
			`["package:u/Pkg@v1.0.0", "submodule:u/Sub", "u/Live/clone@main", "u/r@v1:x.zip", "u/r/source@v1:x.zip", "u/r/release@v1:", "u/r/release:x.zip", "u/r/other@v1"]`,
			nil,
		},
		{"three segments need a dotted host or a marker", `["a/b/c@v1"]`, nil},
		{
			// The colon here belongs to the host, not to a kind prefix — the shape the
			// dependency tests' own local server produces.
			"a host carrying a port is not a kind prefix",
			`["127.0.0.1:8080/o/c@v1.0.0"]`,
			[]Dependency{
				{Host: "127.0.0.1:8080", Owner: "o", Repo: "c", Tag: "v1.0.0", RepoURL: "https://127.0.0.1:8080/o/c", RepoID: "127.0.0.1:8080/o/c"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseDependencyList(tc.raw)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d deps, want %d: %+v", len(got), len(tc.want), got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("dep %d:\n got %+v\nwant %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestDependenciesFromCfg(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		keys     string
		wantID   string
		wantTag  string
		wantKind Kind
	}{
		{"deps in plugin.cfg", "plugin.cfg", `deps=["u/Dep@v1.2.0"]`, "github.com/u/dep", "v1.2.0", KindPackage},
		{"require in plugin.cfg", "plugin.cfg", `require=["u/Required@v2.0.0"]`, "github.com/u/required", "v2.0.0", KindPackage},
		{"require in version.cfg", "version.cfg", `require=["u/Library"]`, "github.com/u/library", "", KindPackage},
		{"a declared /clone is skipped, legacy clone: is source", "plugin.cfg", `require=["u/Live/clone@main", "clone:u/Old@v1.0.0"]`, "github.com/u/old", "v1.0.0", KindPackage},
		{
			"require wins over deps",
			"plugin.cfg",
			"deps=[\"u/Old@v1.0.0\"]\nrequire=[\"u/New@v3.0.0\"]",
			"github.com/u/new",
			"v3.0.0",
			KindPackage,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := "[plugin]\nname=\"Demo\"\nversion=\"1.0.0\"\n" + tc.keys + "\n"
			if err := os.WriteFile(filepath.Join(dir, tc.filename), []byte(cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			deps, err := Dependencies(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(deps) != 1 || deps[0].RepoID != tc.wantID || deps[0].Tag != tc.wantTag || deps[0].Kind != tc.wantKind {
				t.Errorf("unexpected deps: %+v", deps)
			}
		})
	}

	t.Run("empty require overrides deps", func(t *testing.T) {
		dir := t.TempDir()
		cfg := "[plugin]\ndeps=[\"u/Old@v1.0.0\"]\nrequire=[]\n"
		if err := os.WriteFile(filepath.Join(dir, "version.cfg"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		deps, err := Dependencies(dir)
		if err != nil {
			t.Fatal(err)
		}
		if deps != nil {
			t.Errorf("empty require should override deps; got %+v", deps)
		}
	})

	// No plugin.cfg/version.cfg → no deps, no error.
	if deps, err := Dependencies(t.TempDir()); err != nil || deps != nil {
		t.Errorf("expected nil deps for a dir without config; got %+v err=%v", deps, err)
	}
}

func TestMissingDeps(t *testing.T) {
	root := t.TempDir()
	addonDir := filepath.Join(root, "addons", "a")
	if err := os.MkdirAll(addonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `[plugin]
name="A"
deps=["u/Present@v1.0.0", "u/Absent@v1.0.0", "u/Stale@v2.0.0", "u/Tagless"]
`
	if err := os.WriteFile(filepath.Join(addonDir, "plugin.cfg"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}

	a := Addon{Name: "A", URL: "https://github.com/u/A", Path: "addons/a"}
	manifest := []Addon{
		a,
		{Name: "Present", URL: "https://github.com/u/Present", Tag: "v1.1.0"}, // satisfies >=1.0.0
		{Name: "Stale", URL: "https://github.com/u/Stale", Tag: "v1.0.0"},     // < v2.0.0 → missing
		{Name: "Tagless", URL: "https://github.com/u/Tagless"},                // present → satisfies tagless
		// u/Absent has no entry → missing
	}

	missing, err := MissingDeps(a, root, manifest)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, d := range missing {
		got[d.RepoID] = true
	}
	if len(got) != 2 || !got["github.com/u/absent"] || !got["github.com/u/stale"] {
		t.Errorf("expected Absent + Stale missing, got %v", got)
	}

	// An addon with no recorded path declares nothing (not installed).
	if missing, err := MissingDeps(Addon{Name: "A", URL: a.URL}, root, manifest); err != nil || missing != nil {
		t.Errorf("expected nil for an addon with no path; got %v err=%v", missing, err)
	}
}

// installedDep builds a present Status for an addon dir under root, writing a
// plugin.cfg declaring deps (deps="" writes none). Returns the Status for use in
// an OrphanDeps statuses slice.
func installedDep(t *testing.T, root, name, url, relPath, deps string, isDep bool, suppress ...string) Status {
	t.Helper()
	dir := filepath.Join(root, relPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "[plugin]\nname=\"" + name + "\"\nversion=\"1.0.0\"\n"
	if deps != "" {
		cfg += "deps=" + deps + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.cfg"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return Status{
		Addon:    Addon{Name: name, URL: url, Path: relPath, Dependency: isDep, SuppressDeps: suppress},
		State:    StateInstalled,
		FullPath: dir,
	}
}

// TestOrphanDeps covers the "unused dependency" flag: an is_dependency entry is orphaned
// unless some present plugin's plugin.cfg (non-suppressed) still declares it.
func TestOrphanDeps(t *testing.T) {
	root := t.TempDir()

	// A (user-chosen) declares Dep and Sup, but suppresses Sup.
	a := installedDep(t, root, "A", "https://github.com/u/A", "addons/a",
		`["u/Dep", "u/Sup"]`, false, "github.com/u/sup")
	// Dep is still needed by A → not orphan.
	dep := installedDep(t, root, "Dep", "https://github.com/u/Dep", "addons/dep", "", true)
	// Sup is declared by A but suppressed → nothing needs it → orphan.
	sup := installedDep(t, root, "Sup", "https://github.com/u/Sup", "addons/sup", "", true)
	// Old was a dependency of something now gone → orphan.
	old := installedDep(t, root, "Old", "https://github.com/u/Old", "addons/old", "", true)
	// Keep is unneeded too but not flagged as a dependency → never orphan.
	keep := installedDep(t, root, "Keep", "https://github.com/u/Keep", "addons/keep", "", false)

	got := OrphanDeps([]Status{a, dep, sup, old, keep})
	want := map[string]bool{"Sup": true, "Old": true}
	if len(got) != len(want) {
		t.Fatalf("orphans = %v, want %v", got, want)
	}
	for name := range want {
		if !got[name] {
			t.Errorf("expected %s to be orphaned; got %v", name, got)
		}
	}

	// When the depender A is not present, its live dep is orphaned too (the graph is
	// read from installed plugins only).
	a.State = StateMissing
	got = OrphanDeps([]Status{a, dep, sup, old, keep})
	if !got["Dep"] {
		t.Errorf("Dep should be orphaned once its depender is absent; got %v", got)
	}
}

// TestSetIsDependency covers the provenance line writer: set inserts is_dependency: true,
// clear removes it (an absent line reads as user-chosen).
func TestSetIsDependency(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "addon_manifest.yml")
	if err := AddEntry(path, "Widget", "https://github.com/u/Widget.git", "addons/widget"); err != nil {
		t.Fatal(err)
	}

	if err := SetIsDependency(path, "Widget", true); err != nil {
		t.Fatal(err)
	}
	if addons, _ := Parse(path); len(addons) != 1 || !addons[0].Dependency {
		t.Fatalf("is_dependency not set: %+v", addons)
	}

	if err := SetIsDependency(path, "Widget", false); err != nil {
		t.Fatal(err)
	}
	if data := string(mustRead(t, path)); strings.Contains(data, "is_dependency") {
		t.Errorf("clearing should remove the line; got:\n%s", data)
	}
}

func TestSemverGE(t *testing.T) {
	cases := []struct {
		a, b           string
		wantGE, wantOK bool
	}{
		{"v1.3.0", "v1.2.0", true, true},
		{"v1.0.0", "v1.2.0", false, true},
		{"1.2.0", "v1.2.0", true, true}, // equal, mixed v-prefix
		{"v1.2", "v1.2.0", true, true},  // shorter == longer when trailing zeros
		{"v2.0.0-rc1", "v1.0.0", true, true},
		{"2024-01-02", "v1.0.0", false, false}, // non-numeric → not comparable
		{"head", "v1.0.0", false, false},
	}
	for _, tc := range cases {
		ge, ok := semverGE(tc.a, tc.b)
		if ge != tc.wantGE || ok != tc.wantOK {
			t.Errorf("semverGE(%q,%q) = (%v,%v), want (%v,%v)", tc.a, tc.b, ge, ok, tc.wantGE, tc.wantOK)
		}
	}
}

func TestSatisfiedByTag(t *testing.T) {
	d := Dependency{Tag: "v1.2.0"}
	if sat, verified := d.SatisfiedByTag("v1.3.0"); !sat || !verified {
		t.Errorf("v1.3.0 should satisfy >=v1.2.0 (verified)")
	}
	if sat, verified := d.SatisfiedByTag("v1.0.0"); sat || !verified {
		t.Errorf("v1.0.0 should not satisfy >=v1.2.0 (verified)")
	}
	if sat, verified := d.SatisfiedByTag(""); sat || verified {
		t.Errorf("a tag-less (HEAD) install should be unverified, not satisfied")
	}
}

// TestAddDepEntry covers the shared resolve+add used by both the recursive install and
// the TUI's per-dep add: a tagless dep lands repo-only, and the is_dependency flag
// follows asDependency. The tagged resolution path needs a network/archive hit and is
// covered indirectly through ResolveDepAsset.
func TestAddDepEntry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "addon_manifest.yml")
	dep := Dependency{RepoID: "github.com/u/widget", RepoURL: "https://github.com/u/Widget"}

	// The entry is keyed by identity, which is also lower-cased — the url's "Widget"
	// casing is not part of the key.
	entry, added, err := AddDepEntry(context.Background(), path, dep, true)
	if err != nil || !added || entry.Name != "github.com/u/widget" {
		t.Fatalf("AddDepEntry = (%q, %v, %v), want (github.com/u/widget, true, nil)", entry.Name, added, err)
	}
	addons, err := Parse(path)
	if err != nil || len(addons) != 1 {
		t.Fatalf("Parse = %v, %v; want one entry", addons, err)
	}
	got := addons[0]
	if got.Name != "github.com/u/widget" || got.URL != "https://github.com/u/Widget.git" || got.Tag != "" || !got.Dependency {
		t.Errorf("tagless dep should land repo-only with is_dependency set; got %+v", got)
	}

	// A user-chosen add records no provenance.
	if _, _, err := AddDepEntry(context.Background(), path, Dependency{RepoID: "github.com/u/plain", RepoURL: "https://github.com/u/Plain"}, false); err != nil {
		t.Fatal(err)
	}
	addons, _ = Parse(path)
	plain := IndexByRepo(addons)["github.com/u/plain"]
	if len(addons) != 2 || plain.Dependency {
		t.Errorf("asDependency=false should leave is_dependency unset; got %+v", addons)
	}

	// A tagged dep whose asset can't be resolved (dead ctx fails the lookup fast)
	// reports the error and writes nothing.
	dead, cancel := context.WithCancel(context.Background())
	cancel()
	tagged := Dependency{RepoID: "github.com/u/nope", RepoURL: "https://github.com/u/Nope", Tag: "v9.9.9"}
	if _, added, err := AddDepEntry(dead, path, tagged, true); err == nil || added || !strings.Contains(err.Error(), "github.com/u/nope") {
		t.Errorf("unresolvable tagged dep = (added=%v, err=%v), want an error naming the dependency", added, err)
	}
	if addons, _ = Parse(path); len(addons) != 2 {
		t.Errorf("a skipped dep should write nothing; got %+v", addons)
	}
}

// TestAddDepEntryClone covers what a typed `/clone` spec becomes in the manifest: the
// canonical .git url, the branch in tag:, kind: clone, and no version — a checkout tracks
// a branch, so there is nothing to pin. It also asserts the path costs no network call:
// a branch has no release to resolve, and a dead context would fail any lookup attempted.
func TestAddDepEntryClone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "addon_manifest.yml")

	dead, cancel := context.WithCancel(context.Background())
	cancel()

	branch, _ := ParseRepoSpec("u/Live/clone@main")
	entry, added, err := AddDepEntry(dead, path, branch, true)
	if err != nil || !added {
		t.Fatalf("AddDepEntry = (%v, %v), want (true, nil)", added, err)
	}
	if entry.Kind != KindClone || entry.Tag != "main" || entry.URL != "https://github.com/u/Live.git" {
		t.Fatalf("clone entry = %+v", entry)
	}

	// No branch named: the entry records none either, and the install fills in whatever
	// the remote's default turned out to be (see pinInstalled).
	def, _ := ParseRepoSpec("u/Default/clone")
	if _, added, err := AddDepEntry(dead, path, def, true); err != nil || !added {
		t.Fatalf("default-branch clone = (%v, %v), want (true, nil)", added, err)
	}

	addons, err := Parse(path)
	if err != nil || len(addons) != 2 {
		t.Fatalf("Parse = %v, %v; want two entries", addons, err)
	}
	byRepo := IndexByRepo(addons)
	live := byRepo["github.com/u/live"]
	if live.Kind != KindClone || live.Tag != "main" || live.Version != "" || !live.Dependency {
		t.Errorf("recorded clone = %+v, want kind clone on branch main with no version", live)
	}
	if other := byRepo["github.com/u/default"]; other.Kind != KindClone || other.Tag != "" {
		t.Errorf("recorded default-branch clone = %+v, want kind clone with no tag", other)
	}
}

func TestDepStatusNeedsAttention(t *testing.T) {
	cases := []struct {
		ds    DepStatus
		want  bool
		label string
	}{
		{DepStatus{State: DepInstalled}, false, "installed"},
		{DepStatus{State: DepMissing}, true, "missing"},
		{DepStatus{State: DepNotInstalled}, true, "not_installed"},
		{DepStatus{State: DepOutdated}, true, "outdated"},
		{DepStatus{State: DepMissing, Suppressed: true}, false, "missing"},
		{DepStatus{State: DepOutdated, Suppressed: true}, false, "outdated"},
	}
	for _, c := range cases {
		if got := c.ds.NeedsAttention(); got != c.want {
			t.Errorf("%+v.NeedsAttention() = %v, want %v", c.ds, got, c.want)
		}
		if got := c.ds.State.String(); got != c.label {
			t.Errorf("%d.String() = %q, want %q", c.ds.State, got, c.label)
		}
	}
}
