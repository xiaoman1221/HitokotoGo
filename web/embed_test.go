package web

import (
	"io/fs"
	"testing"
)

func TestDistIsAvailableBeforeFrontendBuild(t *testing.T) {
	if _, err := fs.Stat(Dist(), ".gitkeep"); err != nil {
		t.Fatalf("embedded dist placeholder is missing: %v", err)
	}
}
