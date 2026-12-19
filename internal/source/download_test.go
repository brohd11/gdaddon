package source

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

const (
	browserURL  = "https://github.com/u/r/releases/download/v1.0.0/addon.zip"
	apiAssetURL = "https://api.github.com/repos/u/r/releases/assets/7"
	releasesURL = "https://api.github.com/repos/u/r/releases?per_page=30"
)

// assetHTTP serves full URLs from routes (status 0 = 200) and records each request as
// "URL Accept". The asset API URL returns the file only for application/octet-stream,
// as GitHub does.
func assetHTTP(t *testing.T, routes map[string]tagPage) *[]string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("GITHUB_TOKEN", "test-token")
	var calls []string
	orig := http.DefaultClient.Transport
	t.Cleanup(func() { http.DefaultClient.Transport = orig })
	http.DefaultClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		accept := r.Header.Get("Accept")
		calls = append(calls, r.URL.String()+" "+accept)
		p, ok := routes[r.URL.String()]
		if !ok {
			t.Errorf("unexpected request: %s", r.URL)
			return nil, fmt.Errorf("unexpected request")
		}
		if r.URL.String() == apiAssetURL && accept != "application/octet-stream" {
			p = tagPage{body: `{"name":"addon.zip"}`}
		}
		if p.status == 0 {
			p.status = http.StatusOK
		}
		return &http.Response{StatusCode: p.status, Status: http.StatusText(p.status), Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(p.body)), Request: r}, nil
	})
	return &calls
}

func readAsset(t *testing.T, url string) (string, error) {
	t.Helper()
	resp, err := OpenAsset(context.Background(), url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func TestOpenAssetPublic(t *testing.T) {
	calls := assetHTTP(t, map[string]tagPage{browserURL: {body: "ZIP"}})
	body, err := readAsset(t, browserURL)
	if err != nil || body != "ZIP" {
		t.Fatalf("body=%q err=%v", body, err)
	}
	if len(*calls) != 1 {
		t.Fatalf("public asset made extra requests: %v", *calls)
	}
}

func TestOpenAssetPrivateFallsBackToAPI(t *testing.T) {
	calls := assetHTTP(t, map[string]tagPage{
		browserURL:  {status: http.StatusNotFound},
		releasesURL: {body: `[{"tag_name":"v1.0.0","assets":[{"name":"addon.zip","url":"` + apiAssetURL + `","browser_download_url":"` + browserURL + `"}]}]`},
		apiAssetURL: {body: "ZIP"},
	})
	body, err := readAsset(t, browserURL)
	if err != nil || body != "ZIP" {
		t.Fatalf("body=%q err=%v calls=%v", body, err, *calls)
	}
	if last := (*calls)[len(*calls)-1]; last != apiAssetURL+" application/octet-stream" {
		t.Fatalf("last request = %q", last)
	}
}

func TestOpenAssetNotListed(t *testing.T) {
	assetHTTP(t, map[string]tagPage{
		browserURL:  {status: http.StatusNotFound},
		releasesURL: {body: `[{"tag_name":"v1.0.0","assets":[]}]`},
	})
	_, err := readAsset(t, browserURL)
	if err == nil || !strings.Contains(err.Error(), "Not Found") || !strings.Contains(err.Error(), "private repo?") {
		t.Fatalf("err = %v", err)
	}
}
