package ast

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"os"
	"path/filepath"
	"testing"
)

func init() {
	global.GVA_CONFIG.AutoCode.Root, _ = filepath.Abs("../../../")
	global.GVA_CONFIG.AutoCode.Server = "server"
}

func copyAstFixture(t *testing.T, sourcePath string) string {
	t.Helper()

	data, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	tempPath := filepath.Join(t.TempDir(), filepath.Base(sourcePath))
	if err := os.WriteFile(tempPath, data, 0644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return tempPath
}
