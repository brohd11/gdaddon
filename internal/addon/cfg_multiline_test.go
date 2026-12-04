package addon

import (
	"os"
	"path/filepath"
	"testing"

	gdpspec "github.com/brohd11/go-gdpackage-spec"
)

func TestConfigMultilineMetadata(t *testing.T) {
	for _, filename := range gdpspec.Names {
		for _, section := range []string{"plugin", "addon", "package"} {
			for _, key := range []string{"require", "deps"} {
				t.Run(filename+"/"+section+"/"+key, func(t *testing.T) {
					dir := t.TempDir()
					body := "[plugin]\nname=\"Base\"\nversion=\"0.0.1\"\n[" + section + "]\n" +
						"name=\"Example\"\nversion=\"1.2.3\"\nsource=\"u/example\"\npath=\"addons/example\"\n" +
						key + "=[\n\"u/First@v1.0.0\", ; first\n\n# second follows\n  \"u/Second@v2.0.0\",\n]\n"
					if err := os.WriteFile(filepath.Join(dir, filename), []byte(body), 0o600); err != nil {
						t.Fatal(err)
					}
					deps, err := Dependencies(dir)
					if err != nil || len(deps) != 2 || deps[0].Repo != "First" || deps[1].Tag != "v2.0.0" {
						t.Fatalf("Dependencies = %+v, %v", deps, err)
					}
					if getLocalPluginName(dir) != "Example" || getLocalPluginVersion(dir) != "1.2.3" ||
						SourceURL(dir) != "https://github.com/u/example" || installDir(dir) != "addons/example" {
						t.Fatal("multiline array hid scalar metadata")
					}
					version, err := ReadConfigVersion(dir)
					if err != nil || version.Version != "1.2.3" {
						t.Fatalf("ReadConfigVersion = %+v, %v", version, err)
					}
				})
			}
		}
	}
}

func TestMultilineRequirePrecedence(t *testing.T) {
	for _, require := range []string{"[\n]", "[\n\"u/new\",\n]"} {
		dir := t.TempDir()
		body := "[plugin]\ndeps=[\n\"u/old\"\n]\n[addon]\nrequire=" + require
		if err := os.WriteFile(filepath.Join(dir, "plugin.cfg"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		deps, err := Dependencies(dir)
		if err != nil {
			t.Fatal(err)
		}
		if require == "[\n]" && len(deps) != 0 || require != "[\n]" && (len(deps) != 1 || deps[0].Repo != "new") {
			t.Fatalf("unexpected dependencies: %+v", deps)
		}
	}
}
