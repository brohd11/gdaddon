package addon

import (
	"os"
	"path/filepath"

	"github.com/brohd11/goutil/strutil"

	gdpspec "github.com/brohd11/go-gdpackage-spec"
)

// placement is one source folder in the staging tree and the project-root-relative
// path it should be installed to.
type placement struct {
	src     string
	destRel string
}

// pluginDirs returns every directory under root holding an addon config, dropping matches
// nested in another (a sub-addon belongs to its parent).
func pluginDirs(root string) []string {
	var dirs []string
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || !info.IsDir() {
			return nil
		}
		if gdpspec.Has(path) {
			dirs = append(dirs, path)
		}
		return nil
	})

	var pruned []string
	for _, d := range dirs {
		nested := false
		for _, other := range dirs {
			if other != d && isUnder(d, other) {
				nested = true
				break
			}
		}
		if !nested {
			pruned = append(pruned, d)
		}
	}
	return pruned
}

// isUnder reports whether path is a strict descendant of base.
func isUnder(path, base string) bool {
	rel, ok := strutil.RelUnder(base, path)
	return ok && rel != "."
}

// resolveInstall decides where staged content lands, relative to the project root: the
// spec's install mode (go-gdpackage-spec Place, SPEC.md section 4). stagingRoot is the raw
// extracted tree; the spec strips a wrapper folder itself, which is why it is told whether the
// tree is a host-generated source archive. definedPath is the manifest's pinned path, name the
// fallback folder name.
func resolveInstall(stagingRoot, name, definedPath string, sourceArchive bool) ([]placement, error) {
	ps, err := gdpspec.PlaceDir(stagingRoot, gdpspec.PlaceOptions{
		Mode: gdpspec.ModeInstall, Name: name, Pinned: definedPath, SourceArchive: sourceArchive,
	})
	if err != nil {
		return nil, err
	}
	out := make([]placement, len(ps))
	for i, p := range ps {
		out[i] = placement{src: filepath.Join(stagingRoot, filepath.FromSlash(p.Src)), destRel: p.Dest}
	}
	return out, nil
}
