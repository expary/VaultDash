package service

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"gorm.io/gorm"
)

var (
	errMissing   = errors.New("未找到这条 Bot 记录，请刷新后重试")
	errStorage   = errors.New("暂时无法访问 Bot 数据，请稍后重试")
	errDuplicate = errors.New("该 Bot 已暂存，请在已有记录中更新 Token")
	tokenInText  = regexp.MustCompile(`[0-9]+:[A-Za-z0-9_-]{20,}`)
)

func (s *TgBotService) owned(ctx context.Context, owner uint) *gorm.DB {
	return s.db.WithContext(ctx).Model(&model.TgBot{}).Where("owner_id = ?", owner)
}

func (s *TgBotService) GetTgBotList(ctx context.Context, owner uint, q request.TgBotSearch) (list []model.TgBot, total int64, err error) {
	db := s.owned(ctx, owner)
	if term := strings.TrimSpace(q.Keyword); term != "" {
		text := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(term) + "%"
		handle := strings.TrimPrefix(text, "%@")
		if handle != text {
			handle = "%" + handle
		}
		db = db.Where("(name LIKE ? ESCAPE '!' OR bot_id LIKE ? ESCAPE '!' OR note LIKE ? ESCAPE '!' OR telegram_name LIKE ? ESCAPE '!' OR username LIKE ? ESCAPE '!')", text, text, text, text, handle)
	}
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, errStorage
	}
	if err := db.Omit("SealedToken", "OwnerID", "AvatarKey").Order("updated_at DESC, id DESC").Scopes(q.Paginate()).Find(&list).Error; err != nil {
		return nil, 0, errStorage
	}
	if len(list) == 0 {
		return list, total, nil
	}
	ids := make([]uint, len(list))
	for i := range list {
		ids[i] = list[i].ID
	}
	// 绑定关系决定占用，停用仓库、停止轮询或重新检测 Token 都不会释放 Bot。
	occupied, err := occupiedBots(s.db.WithContext(ctx), owner, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range list {
		list[i].Occupied = occupied[list[i].ID]
	}
	return list, total, nil
}

func occupiedBots(db *gorm.DB, owner uint, ids []uint) (map[uint]bool, error) {
	var bound []uint
	if db.Model(&model.TgWarehouse{}).Where("owner_id = ? AND bot_record_id IN ?", owner, ids).Distinct().Pluck("bot_record_id", &bound).Error != nil {
		return nil, errStorage
	}
	occupied := make(map[uint]bool, len(bound))
	for _, id := range bound {
		occupied[id] = true
	}
	return occupied, nil
}

// botDetails 校验可搜索字段，避免在名称和备注中存入明文 Token。
func botDetails(input request.TgBotInfo, botID string) (string, string, error) {
	name, note := strings.TrimSpace(input.Name), strings.TrimSpace(input.Note)
	if tokenInText.MatchString(name) || tokenInText.MatchString(note) {
		return "", "", errors.New("请将 Token 填入专用输入框，不要写入名称或备注")
	}
	if name == "" {
		name = "Bot " + botID
	}
	return name, note, nil
}

func (s *TgBotService) CreateTgBot(ctx context.Context, owner uint, input request.TgBotInfo) error {
	botID, sealed, err := s.parseToken(input.SealedToken)
	if err != nil {
		return err
	}
	name, note, err := botDetails(input, botID)
	if err != nil {
		return err
	}
	entry := model.TgBot{OwnerID: owner, BotID: botID, Name: name, Note: note, SealedToken: sealed}
	if err := s.db.WithContext(ctx).Create(&entry).Error; err != nil {
		var count int64
		if s.owned(ctx, owner).Where("bot_id = ?", botID).Count(&count).Error == nil && count > 0 {
			return errDuplicate
		}
		return errStorage
	}
	return nil
}

func (s *TgBotService) UpdateTgBot(ctx context.Context, owner, id uint, input request.TgBotInfo) error {
	var entry model.TgBot
	err := s.owned(ctx, owner).Select("bot_id").Where("id = ?", id).Take(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errMissing
	}
	if err != nil {
		return errStorage
	}
	name, note, err := botDetails(input, entry.BotID)
	if err != nil {
		return err
	}
	changes := map[string]any{"name": name, "note": note}
	if input.SealedToken != "" {
		botID, sealed, err := s.parseToken(input.SealedToken)
		if err != nil {
			return err
		}
		if botID != entry.BotID {
			return errors.New("新 Token 属于另一个 Bot，请单独添加")
		}
		changes["sealed_token"] = sealed
		changes["status"] = "unchecked"
		changes["checked_at"] = nil
	}
	return fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		if err := mutationResult(tx.Model(&model.TgBot{}).Where("owner_id = ? AND id = ? AND api_mode <> ?", owner, id, "switching").Updates(changes)); err != nil {
			return err
		}
		if input.SealedToken != "" {
			// 替换 Token 后由管理员重新确认是否启用，避免接管其他更新服务。
			return fileResult(tx.Model(&model.TgFileConfig{}).Where("owner_id = ? AND bot_record_id = ?", owner, id).Updates(map[string]any{"enabled": false, "active_bot_id": nil, "status": "stopped", "last_error": "Token 已更换，请重新核验后启用。"}).Error)
		}
		return nil
	})
}

// DeleteTgBot 移除本地密文及其群聊缓存，避免软删除后仍保留密文。
func (s *TgBotService) DeleteTgBot(ctx context.Context, owner, id uint) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := mutationResult(tx.Unscoped().Where("id = ? AND owner_id = ? AND api_mode <> ?", id, owner, "switching").Delete(&model.TgBot{})); err != nil {
			return err
		}
		var count int64
		if tx.Model(&model.TgWarehouse{}).Where("bot_record_id = ? AND owner_id = ?", id, owner).Count(&count).Error != nil {
			return errStorage
		}
		if count > 0 {
			return errors.New("请先移除关联的资源索引并解绑文件仓库，再移除 Bot")
		}
		for _, table := range model.FileModels() {
			if tx.Where("bot_record_id = ? AND owner_id = ?", id, owner).Delete(table).Error != nil {
				return errStorage
			}
		}
		if tx.Where("bot_record_id = ?", id).Delete(&model.TgBotGroup{}).Error != nil {
			return errStorage
		}
		return nil
	})
}

func mutationResult(tx *gorm.DB) error {
	if tx.Error != nil {
		return errStorage
	}
	if tx.RowsAffected == 0 {
		return errMissing
	}
	return nil
}
