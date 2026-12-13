package system

import (
	"path/filepath"
	"testing"
)

func TestRootRelativeFilePath(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "server", "demo.go")
	rel, err := rootRelativeFilePath(inside, root)
	if err != nil {
		t.Fatalf("rootRelativeFilePath() unexpected error: %v", err)
	}
	if rel != filepath.Join("server", "demo.go") {
		t.Fatalf("rootRelativeFilePath() = %q", rel)
	}

	outside := filepath.Join(filepath.Dir(root), "outside.go")
	if _, err := rootRelativeFilePath(outside, root); err == nil {
		t.Fatal("rootRelativeFilePath() accepted path outside root")
	}
}
