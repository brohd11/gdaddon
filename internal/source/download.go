package source

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/brohd11/gdaddon/internal/restrule"
)

// OpenAsset GETs an asset URL for the caller to stream and close. A 404 on an uploaded
// release asset is retried through the host's asset API (ReleasesRule.AssetAPIURLPath):
// GitHub answers a private repo's browser_download_url with 404 even with a token, but
// serves the file from the API asset URL. Public assets cost no extra request.
func OpenAsset(ctx context.Context, rawURL string) (*http.Response, error) {
	resp, err := restrule.Get(ctx, rawURL)
	var status *restrule.StatusError
	if err == nil || !errors.As(err, &status) || status.Code != http.StatusNotFound {
		return resp, err
	}
	apiURL, accept, ok := assetAPIURL(ctx, rawURL)
	if !ok {
		return nil, fmt.Errorf("%w (private repo? set GITHUB_TOKEN or store a git credential for the host)", err)
	}
	return restrule.GetAccept(ctx, apiURL, accept)
}

// assetAPIURL finds rawURL among the repo's uploaded release assets and returns its API
// URL; false when the host has no asset API rule or no release lists the asset.
func assetAPIURL(ctx context.Context, rawURL string) (string, string, bool) {
	ref, err := parseRepoURL(rawURL)
	if err != nil {
		return "", "", false
	}
	rule, ok := ruleForHost(ref.Host)
	if !ok || rule.Releases.URL == "" || rule.Releases.AssetAPIURLPath == "" {
		return "", "", false
	}
	endpoint := restrule.Render(rule.Releases.URL, vars(ref.Owner, ref.Repo, "", ""))
	seen := map[string]bool{}
	for endpoint != "" && !seen[endpoint] && ctx.Err() == nil {
		seen[endpoint] = true
		releases, next, err := resolveReleasesPage(ctx, rule, ref.Owner, ref.Repo, endpoint)
		if err != nil {
			return "", "", false
		}
		for _, rel := range releases {
			for _, a := range rel.Assets {
				if a.URL == rawURL && a.APIURL != "" {
					return a.APIURL, rule.Releases.AssetAPIAccept, true
				}
			}
		}
		endpoint = next
	}
	return "", "", false
}
