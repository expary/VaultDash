package service

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
)

// 所有 Bot 请求都使用同一个回环地址，忽略旧记录中的模式及切换状态。
const localBotEndpoint = "http://127.0.0.1:8081"
const maxUploadFileSize int64 = 2000 << 20

// 本地 getFile 返回绝对路径，只接受对应 Bot 的媒体目录。路径可能包含 Token，禁止记录或返回。
func openTelegramFile(token, path string) *os.File {
	dir := os.Getenv("VAULTDASH_TG_FILES_DIR")
	if !filepath.IsAbs(dir) || !filepath.IsAbs(path) || !tokenPattern.MatchString(token) {
		return nil
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsLocal(rel) {
		// systemd 的 StateDirectory 可能是符号链接。本地服务会返回它的真实目录。
		// 只解析已配置的根目录，后续仍在指定 Bot 的 os.Root 中读取。
		canonical, resolveErr := filepath.EvalSymlinks(dir)
		if resolveErr != nil {
			return nil
		}
		rel, err = filepath.Rel(canonical, path)
		if err != nil || !filepath.IsLocal(rel) {
			return nil
		}
	}
	folder, name, ok := strings.Cut(rel, string(filepath.Separator))
	if !ok || (folder != token && folder != strings.Replace(token, ":", "~", 1)) || !telegramFilePath.MatchString(name) {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	sub, err := root.OpenRoot(folder)
	if err != nil {
		return nil
	}
	defer sub.Close()
	file, err := sub.Open(name)
	if err != nil {
		return nil
	}
	return file
}
func localAvatar(token, path string) []byte {
	file := openTelegramFile(token, path)
	if file == nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxAvatarBytes {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
	if err != nil || len(data) > maxAvatarBytes {
		return nil
	}
	return thumbnail(data)
}

// 仅探测固定回环地址。本地服务根路径返回 Bot API JSON 404，检测过程不发送任何 Bot 凭据。
func (s *TgBotService) localReady(ctx context.Context) bool {
	dir := os.Getenv("VAULTDASH_TG_FILES_DIR")
	if !filepath.IsAbs(dir) {
		return false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	root.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, localBotEndpoint+"/", nil)
	if err != nil {
		return false
	}
	_, status, _ := telegramResponse[bool](s.client, req, "")
	return status == http.StatusNotFound
}

// GetTgBotEndpoint 只返回共享服务的状态，不读取任何 Bot 记录。
func (s *TgBotService) GetTgBotEndpoint(ctx context.Context) res.TgBotEndpoint {
	return res.TgBotEndpoint{LocalAddress: localBotEndpoint, LocalReady: s.localReady(ctx), MaxFileSize: maxUploadFileSize}
}
