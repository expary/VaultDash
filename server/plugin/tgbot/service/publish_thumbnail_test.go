package service

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPublishThumbnail(t *testing.T) {
	for _, name := range []string{"file_6.png", "file_6"} {
		t.Run(name, func(t *testing.T) {
			f := newPublisher(t)
			ctx := t.Context()
			item := f.items[0]
			require.NoError(t, f.s.db.Model(&item).Updates(map[string]any{"kind": "document", "file_name": "cover.png"}).Error)
			dir := t.TempDir()
			t.Setenv("VAULTDASH_TG_FILES_DIR", dir)
			path := filepath.Join(dir, mockToken, "documents", name)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
			var buf bytes.Buffer
			require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 800, 400))))
			require.NoError(t, os.WriteFile(path, buf.Bytes(), 0600))
			f.send = func(method string, p map[string]any) (int, string) {
				require.Equal(t, "getFile", method)
				require.Equal(t, item.FileID, p["file_id"])
				return 200, fmt.Sprintf(`{"ok":true,"result":{"file_path":%q}}`, path)
			}
			_, err := f.s.GetTgPublishThumbnail(ctx, 11, item.ID)
			require.Error(t, err)
			_, err = f.s.GetTgPublishThumbnail(ctx, 10, f.items[2].ID)
			require.ErrorIs(t, err, errPublishMedia)
			require.NotContains(t, f.calls, "getFile")
			thumb, err := f.s.GetTgPublishThumbnail(ctx, 10, item.ID)
			require.NoError(t, err)
			data, err := base64.StdEncoding.DecodeString(thumb)
			require.NoError(t, err)
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
			require.NoError(t, err)
			require.Equal(t, 360, cfg.Width)
			require.Equal(t, 180, cfg.Height)
			require.NoError(t, os.WriteFile(path, []byte("invalid image"), 0600))
			thumb, err = f.s.GetTgPublishThumbnail(ctx, 10, item.ID)
			require.ErrorIs(t, err, errPublishMedia)
			require.Empty(t, thumb)
		})
	}
}
