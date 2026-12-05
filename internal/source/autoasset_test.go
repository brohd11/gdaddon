package source

import "testing"

func TestAutoAsset(t *testing.T) {
	upload := Asset{Name: "addon.zip", URL: "https://h/dl/addon.zip"}
	upload2 := Asset{Name: "other.zip", URL: "https://h/dl/other.zip"}
	gen := Asset{Name: "Source code (zip)", URL: "https://h/archive.zip", Generated: true}

	t.Run("single uploaded asset wins over the source archive", func(t *testing.T) {
		got, ok := AutoAsset(Release{Assets: []Asset{upload, gen}})
		if !ok || got.URL != upload.URL {
			t.Errorf("got %q ok=%v, want the uploaded asset", got.URL, ok)
		}
	})
	t.Run("no uploaded asset falls back to the generated source archive", func(t *testing.T) {
		got, ok := AutoAsset(Release{Assets: []Asset{gen}})
		if !ok || got.URL != gen.URL {
			t.Errorf("got %q ok=%v, want the source archive", got.URL, ok)
		}
	})
	t.Run("multiple uploaded assets are ambiguous", func(t *testing.T) {
		if _, ok := AutoAsset(Release{Assets: []Asset{upload, upload2, gen}}); ok {
			t.Errorf("expected ok=false for 2+ uploaded assets")
		}
	})
	t.Run("Uploads leaves out the generated archive", func(t *testing.T) {
		if n := len(Uploads(Release{Assets: []Asset{upload, upload2, gen}})); n != 2 {
			t.Errorf("Uploads = %d, want 2", n)
		}
	})
	t.Run("a gdsh build beside the plugin zip is not a candidate", func(t *testing.T) {
		plugin := Asset{Name: "namespace-0.8.3.zip", URL: "https://h/dl/namespace-0.8.3.zip"}
		gdsh := Asset{Name: "namespace-gdsh.zip", URL: "https://h/dl/namespace-gdsh.zip"}
		got, ok := AutoAsset(Release{Assets: []Asset{plugin, gdsh, gen}})
		if !ok || got.URL != plugin.URL {
			t.Errorf("got %q ok=%v, want the plugin zip", got.URL, ok)
		}
		if _, ok := AutoAsset(Release{Assets: []Asset{gdsh, gen}}); ok {
			t.Errorf("a release of only gdsh builds must not fall back to source or pick one")
		}
		archived := Asset{Name: "namespace-gdsh.zip (archived)", URL: "file:///a.zip"}
		if n := len(AddonUploads(Release{Assets: []Asset{plugin, archived}})); n != 1 {
			t.Errorf("AddonUploads kept the archived gdsh build: %d uploads", n)
		}
		if _, ok := AutoAsset(Release{Assets: []Asset{upload, upload2, gdsh}}); ok {
			t.Errorf("two addon uploads stay ambiguous with a gdsh build beside them")
		}
	})
	t.Run("empty release", func(t *testing.T) {
		if _, ok := AutoAsset(Release{}); ok {
			t.Errorf("expected ok=false for a release with no assets")
		}
	})
}
