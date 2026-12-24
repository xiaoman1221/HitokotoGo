package web

import (
	"io/fs"
	"regexp"
	"testing"
)

func TestDistIsAvailableBeforeFrontendBuild(t *testing.T) {
	if _, err := fs.Stat(Dist(), ".gitkeep"); err != nil {
		t.Fatalf("embedded dist placeholder is missing: %v", err)
	}
}

// TestDistServesBuiltFrontend ensures that once `npm run build` has produced
// dist/index.html, the embedded filesystem carries the page together with
// every asset it references. A binary compiled after the frontend build then
// serves the site without a separate web directory.
func TestDistServesBuiltFrontend(t *testing.T) {
	dist := Dist()
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		t.Skipf("frontend has not been built yet: %v", err)
	}
	assets := regexp.MustCompile(`assets/[A-Za-z0-9_.-]+\.(?:js|css)`).FindAllString(string(index), -1)
	if len(assets) == 0 {
		t.Fatal("index.html does not reference any built assets")
	}
	for _, asset := range assets {
		info, err := fs.Stat(dist, asset)
		if err != nil {
			t.Errorf("asset %s referenced by index.html is not embedded: %v", asset, err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("embedded asset %s is empty", asset)
		}
	}
}
