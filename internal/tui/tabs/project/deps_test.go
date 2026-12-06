package project

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brohd11/bubblestack/components"
	"github.com/brohd11/bubblestack/core"
	"github.com/brohd11/bubblestack/tuitest"
	"github.com/brohd11/gdaddon/internal/addon"
	"github.com/brohd11/gdaddon/internal/tui/appctx"

	tea "charm.land/bubbletea/v2"
)

func TestDependencySkipDetails(t *testing.T) {
	for _, mode := range []string{"mixed", "all skipped", "network"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("USERPROFILE", os.Getenv("HOME"))
			t.Setenv("GITHUB_TOKEN", "test-token")
			transport := http.DefaultClient.Transport
			t.Cleanup(func() { http.DefaultClient.Transport = transport })
			http.DefaultClient.Transport = updateTransport(func(r *http.Request) (*http.Response, error) {
				if mode == "network" {
					return nil, fmt.Errorf("network unavailable")
				}
				body := `[]`
				if r.URL.Path == "/repos/u/good/tags" {
					body = `[{"name":"v1.0.0"}]`
				} else if r.URL.Path != "/repos/u/missing/tags" {
					t.Fatalf("unexpected request: %s", r.URL)
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			root := t.TempDir()
			dir := filepath.Join(root, "addons", "root")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			require := `"u/missing@v2.0.0"`
			if mode == "mixed" {
				require += `,"u/good@v1.0.0"`
			}
			if err := os.WriteFile(filepath.Join(dir, "plugin.cfg"), []byte("[plugin]\nrequire=["+require+"]\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			manifest := filepath.Join(root, "addon_manifest.yml")
			entry := addon.Addon{Name: "root", URL: "https://github.com/u/root", Path: "addons/root"}
			if err := addon.AddEntryFull(manifest, entry); err != nil {
				t.Fatal(err)
			}
			sh := core.NewShared(&appctx.Ctx{ProjectRoot: root, ManifestPath: manifest})
			loading := newGetDepsLoading(addon.Status{Addon: entry}, sh)
			plan := loading.Run(context.Background())().(depPlan)
			if plan.err != nil || len(plan.skipped) != 1 {
				t.Fatalf("unexpected plan: %+v", plan)
			}
			want := "no Git tag named v2.0.0"
			if mode == "network" {
				want = "network unavailable"
				if strings.Contains(plan.skipped[0], "no Git tag") {
					t.Fatal("network failure reported as a missing tag")
				}
			}
			if !strings.Contains(plan.skipped[0], "github.com/u/missing") || !strings.Contains(plan.skipped[0], want) {
				t.Fatalf("missing dependency diagnostic: %v", plan.skipped)
			}

			var model tea.Model = core.NewRouter(sh, []core.TabEntry{{Title: "Dependencies", New: func(sh *core.Shared) core.Screen {
				return components.NewPicker(nil, components.PickerOpts{Title: "Dependencies"})
			}}})
			model, _ = model.Update(tea.WindowSizeMsg{Width: 120, Height: 35})
			model, _ = model.Update(core.Push(loading).Msg)
			model, _ = model.Update(loading.OnResult(sh, plan).Msg)
			dialog, ok := model.(core.Router).Top().(*components.DialogScreen)
			if !ok || dialog.Overlay != (mode != "mixed") {
				t.Fatalf("expected confirmation for mixed results, popup otherwise; got %T", model.(core.Router).Top())
			}
			body := dialog.Render(sh)
			if !strings.Contains(body, "Skipped:") || !strings.Contains(body, want) || !strings.Contains(body, "github.com/u/missing") {
				t.Fatalf("skip details not displayed: %s", body)
			}
			if mode == "mixed" && (len(plan.add) != 1 || !strings.Contains(body, "github.com/u/good")) {
				t.Fatalf("successful dependency not offered: %+v\n%s", plan, body)
			}
			// Dismissing either view must leave the manifest untouched.
			model, _ = model.Update(tuitest.KeyMsg("esc"))
			if _, ok := model.(core.Router).Top().(*components.PickerScreen); !ok {
				t.Fatal("dismiss did not return to the dependencies screen")
			}
			entries, err := addon.Parse(manifest)
			if err != nil || len(entries) != 1 {
				t.Fatalf("resolution wrote dependencies: %+v, %v", entries, err)
			}
		})
	}
}
