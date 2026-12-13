package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const localBotEndpoint = "http://127.0.0.1:8081"
const cloudBotEndpoint = "https://api.telegram.org"

var errSwitching = errors.New("Bot 正在切换服务，请稍后重试")

type botModeKey struct{}

func botContext(ctx context.Context, mode string) context.Context {
	return context.WithValue(ctx, botModeKey{}, mode)
}
func botEndpoint(ctx context.Context) string {
	if ctx.Value(botModeKey{}) == "local" {
		return localBotEndpoint
	}
	return cloudBotEndpoint
}
func uploadLimit(mode string) int64 {
	if mode == "local" {
		return 2000 << 20
	}
	return 50 << 20
}

// 本地 getFile 返回绝对路径，只接受对应 Bot 的媒体目录。路径可能包含 Token，禁止记录或返回。
func localAvatar(token, path string) []byte {
	dir := os.Getenv("VAULTDASH_TG_FILES_DIR")
	if !filepath.IsAbs(dir) || !filepath.IsAbs(path) || !tokenPattern.MatchString(token) {
		return nil
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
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

// 仅探测固定回环地址。官方服务根路径返回 Bot API JSON 404，检测过程不发送任何 Bot 凭据。
func (s *TgBotService) localReady(ctx context.Context) bool {
	if !filepath.IsAbs(os.Getenv("VAULTDASH_TG_FILES_DIR")) {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, localBotEndpoint+"/", nil)
	if err != nil {
		return false
	}
	_, status, _ := telegramResponse[bool](s.client, req, "")
	return status == http.StatusNotFound
}
func (s *TgBotService) GetTgBotEndpoint(ctx context.Context, owner, id uint) (res.TgBotEndpoint, error) {
	var bot model.TgBot
	if err := s.owned(ctx, owner).Where("id = ?", id).Take(&bot).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return res.TgBotEndpoint{}, errMissing
		}
		return res.TgBotEndpoint{}, errStorage
	}
	var cfg model.TgFileConfig
	if err := s.db.WithContext(ctx).Select("enabled").Where("owner_id = ? AND bot_record_id = ?", owner, id).Limit(1).Find(&cfg).Error; err != nil {
		return res.TgBotEndpoint{}, errStorage
	}
	return res.TgBotEndpoint{Mode: bot.APIMode, SwitchTo: bot.APISwitchTo, LocalAddress: localBotEndpoint, LocalReady: s.localReady(ctx), ReceiverEnabled: cfg.Enabled, CloudAfter: bot.CloudAfter, MaxFileSize: uploadLimit(bot.APIMode)}, nil
}

// 切换由管理员显式确认。停止收发、租约释放并通过预检后才允许向原端点调用 logOut。
func (s *TgBotService) SwitchTgBotEndpoint(ctx context.Context, owner uint, in request.TgBotEndpointReq) error {
	if !in.Confirm || (in.Mode != "local" && in.Mode != "cloud") {
		return errors.New("请确认切换 Bot API 服务")
	}
	var bot model.TgBot
	if err := s.owned(ctx, owner).Where("id = ?", in.ID).Take(&bot).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errMissing
		}
		return errStorage
	}
	pending := bot.APIMode == "switching"
	from, target := bot.APIMode, in.Mode
	if pending {
		if (bot.APISwitchFrom != "cloud" && bot.APISwitchFrom != "local") || bot.APISwitchTo == "" {
			return errors.New("切换状态缺少恢复信息，请联系管理员检查")
		}
		if in.Mode != bot.APISwitchTo {
			return errors.New("请继续上次未完成的服务切换")
		}
		from = bot.APISwitchFrom
	} else if bot.APIMode == in.Mode {
		return nil
	}
	if target == "cloud" && from == "local" && bot.CloudAfter != nil && time.Now().Before(*bot.CloudAfter) {
		return errors.New("云端退出后需等待 10 分钟才能切回")
	}
	if target == "local" && !s.localReady(ctx) {
		return errors.New("本地服务未就绪，请检查服务配置和运行状态")
	}
	id, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || id != bot.BotID {
		return errToken
	}
	fromCtx := botContext(ctx, from)
	if !pending {
		if err = s.pollingAvailable(fromCtx, string(raw)); err != nil {
			return err
		}
	}
	lease := randomFileCode()
	now := time.Now().UTC()
	leaseUntil := now.Add(time.Minute)
	if err = fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		if pending {
			result := tx.Model(&model.TgBot{}).Where("id = ? AND owner_id = ? AND api_mode = ? AND api_switch_to = ? AND (api_switch_until IS NULL OR api_switch_until <= ?)", in.ID, owner, "switching", target, now).Updates(map[string]any{"api_switch_lease": lease, "api_switch_until": leaseUntil})
			if result.Error != nil {
				return errStorage
			}
			if result.RowsAffected != 1 {
				return errSwitching
			}
			return nil
		}
		var live model.TgBot
		if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND api_mode = ? AND sealed_token = ?", in.ID, owner, from, bot.SealedToken).Select("id").Take(&live).Error != nil {
			return errSwitching
		}
		var count int64
		if tx.Model(&model.TgBot{}).Where("bot_id = ? AND id <> ?", bot.BotID, in.ID).Count(&count).Error != nil {
			return errStorage
		}
		if count > 0 {
			return errors.New("该 Bot 存在其他账号的配置，无法单独切换")
		}
		if tx.Model(&model.TgFileConfig{}).Where("bot_record_id = ? AND (enabled = ? OR lease_until > ?)", bot.ID, true, time.Now().UTC()).Count(&count).Error != nil {
			return errStorage
		}
		if count != 0 {
			return errors.New("请先关闭文件接收，并等待当前接收器停止")
		}
		if tx.Model(&model.TgUploadTask{}).Where("bot_record_id = ? AND status NOT IN ?", bot.ID, []string{"success", "cancelled"}).Count(&count).Error != nil {
			return errStorage
		}
		if count != 0 {
			return errors.New("请先完成或取消此 Bot 的上传任务")
		}
		result := tx.Model(&live).Where("api_mode = ?", from).Updates(map[string]any{"api_mode": "switching", "api_switch_from": from, "api_switch_to": target, "api_switch_lease": lease, "api_switch_until": leaseUntil})
		if result.Error != nil {
			return errStorage
		}
		if result.RowsAffected != 1 {
			return errSwitching
		}
		return nil
	}); err != nil {
		return err
	}
	// 关闭浏览器不能中断已经开始的服务切换。
	remote, cancel := context.WithTimeout(botContext(context.WithoutCancel(ctx), from), 15*time.Second)
	defer cancel()
	finish := func() error {
		change := map[string]any{"api_mode": target, "api_switch_from": "", "api_switch_to": "", "api_switch_lease": "", "api_switch_until": nil, "status": "unchecked", "checked_at": nil}
		if from == "cloud" && target == "local" {
			change["cloud_after"] = time.Now().UTC().Add(10 * time.Minute)
		} else if target == "cloud" {
			change["cloud_after"] = nil
		}
		return mutationResult(s.db.Model(&model.TgBot{}).Where("id = ? AND owner_id = ? AND api_mode = ? AND api_switch_lease = ?", bot.ID, owner, "switching", lease).Updates(change))
	}
	ok, status := telegramCall[bool](remote, s.client, string(raw), "logOut", nil)
	if ok && status == http.StatusOK {
		return finish()
	}
	// 上次可能已在 Telegram 完成退出、但进程在保存新模式前中断。
	// 仅在原端点明确返回未授权后探测目标端点，避免把普通网络故障当作切换成功。
	if pending && status == http.StatusUnauthorized {
		targetCtx := botContext(remote, target)
		user, targetStatus := telegramCall[telegramUser](targetCtx, s.client, string(raw), "getMe", nil)
		if targetStatus == http.StatusOK && strconv.FormatInt(user.ID, 10) == bot.BotID {
			return finish()
		}
	}
	_ = s.db.Model(&model.TgBot{}).Where("id = ? AND owner_id = ? AND api_mode = ? AND api_switch_lease = ?", bot.ID, owner, "switching", lease).Updates(map[string]any{"api_switch_lease": "", "api_switch_until": nil}).Error
	return errors.New("原服务未确认退出，切换状态已保留。请检测服务后继续同一目标的切换")
}
