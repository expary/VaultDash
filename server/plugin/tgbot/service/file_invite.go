package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var uploadInviteFormat = regexp.MustCompile(`^[0-9]{6}$`)

// 服务端密钥与每个 Bot 的随机种子共同决定加入码。普通配置、列表和数据库都不包含明文码。
func (s *TgBotService) uploadInviteCode(invite model.TgUploadInvite) string {
	mac := hmac.New(sha256.New, s.key[:])
	fmt.Fprintf(mac, "VaultDash/upload-invite/v1/%d/%d/", invite.OwnerID, invite.BotRecordID)
	mac.Write(invite.Seed)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint64(mac.Sum(nil))%1000000)
}

// 只有后台首次读取或主动换码才写入种子。私聊输入不会生成新码。
func (s *TgBotService) UploadInvite(ctx context.Context, owner, botID uint, rotate bool) (res.TgUploadInviteCode, error) {
	var result res.TgUploadInviteCode
	err := fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var bot model.TgBot
		lock := clause.Locking{Strength: "UPDATE"}
		if err := tx.Clauses(lock).Select("id").Where("owner_id = ? AND id = ?", owner, botID).Take(&bot).Error; err != nil {
			return fileResult(err)
		}
		var invite model.TgUploadInvite
		found := tx.Clauses(lock).Where("owner_id = ? AND bot_record_id = ?", owner, botID).Limit(1).Find(&invite)
		if found.Error != nil {
			return errStorage
		}
		previous := ""
		if found.RowsAffected > 0 {
			previous = s.uploadInviteCode(invite)
			if !rotate {
				result.Code = previous
				return nil
			}
		}
		invite = model.TgUploadInvite{OwnerID: owner, BotRecordID: botID, Seed: make([]byte, 32)}
		for {
			if _, err := rand.Read(invite.Seed); err != nil {
				return errStorage
			}
			result.Code = s.uploadInviteCode(invite)
			if result.Code != previous {
				break
			}
		}
		if found.RowsAffected == 0 {
			return fileResult(tx.Create(&invite).Error)
		}
		return mutationResult(tx.Model(&invite).Where("owner_id = ?", owner).Select("Seed", "WindowStart", "Failures").UpdateColumns(&invite))
	})
	if err != nil {
		return res.TgUploadInviteCode{}, err
	}
	return result, nil
}

// 每个 Bot 的错误计数放在同一行并限制大小，换码时清空。无效参数不进入待审队列。
func (s *TgBotService) joinFileUpload(ctx context.Context, bot model.TgBot, from fileUser, code string) (bool, error) {
	user := strconv.FormatInt(from.ID, 10)
	if from.IsBot || !validTelegramNumber(user) || !uploadInviteFormat.MatchString(code) {
		return false, nil
	}
	joined := false
	err := fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		lock := clause.Locking{Strength: "UPDATE"}
		var cfg model.TgFileConfig
		if err := tx.Clauses(lock).Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", bot.OwnerID, bot.ID, true).Take(&cfg).Error; err != nil {
			return fileResult(err)
		}
		if slices.Contains(cfg.AdminIDs, user) || len(cfg.AdminIDs) >= 100 {
			return nil
		}
		var invite model.TgUploadInvite
		found := tx.Clauses(lock).Where("owner_id = ? AND bot_record_id = ?", bot.OwnerID, bot.ID).Limit(1).Find(&invite)
		if found.Error != nil {
			return errStorage
		}
		if found.RowsAffected == 0 || len(invite.Seed) != 32 {
			return nil
		}
		now := time.Now().UTC()
		if invite.WindowStart == nil || now.Sub(*invite.WindowStart) >= 10*time.Minute || invite.Failures == nil {
			invite.WindowStart = &now
			invite.Failures = make(map[string]int)
		}
		if invite.Failures[user] >= 5 || invite.Failures["total"] >= 30 {
			return nil
		}
		if subtle.ConstantTimeCompare([]byte(s.uploadInviteCode(invite)), []byte(code)) != 1 {
			invite.Failures[user]++
			invite.Failures["total"]++
			return mutationResult(tx.Model(&invite).Where("owner_id = ?", bot.OwnerID).Select("WindowStart", "Failures").UpdateColumns(&invite))
		}
		if err := addUploadAdmin(tx, &cfg, user); err != nil {
			return err
		}
		if err := saveFileUploader(tx, bot.OwnerID, bot.ID, from); err != nil {
			return errStorage
		}
		if err := tx.Where("owner_id = ? AND bot_record_id = ? AND user_id = ?", bot.OwnerID, bot.ID, user).Delete(&model.TgUploadApplication{}).Error; err != nil {
			return errStorage
		}
		joined = true
		return nil
	})
	return joined && err == nil, err
}

// 不改变配置版本、租约或消息位置，下一条消息读取最新授权。
func addUploadAdmin(tx *gorm.DB, cfg *model.TgFileConfig, user string) error {
	if slices.Contains(cfg.AdminIDs, user) {
		return nil
	}
	if len(cfg.AdminIDs) >= 100 {
		return errors.New("上传管理员已达 100 人，请先移除不再需要的管理员")
	}
	cfg.AdminIDs = append(cfg.AdminIDs, user)
	return mutationResult(tx.Model(cfg).Select("AdminIDs").UpdateColumns(cfg))
}

func (s *TgBotService) RemoveTgUploadAdmin(ctx context.Context, owner uint, in request.RemoveTgUploadAdminReq) error {
	if !validTelegramNumber(in.UserID) {
		return errors.New("请检查管理员 ID")
	}
	if _, err := s.findBot(ctx, owner, in.BotRecordID); err != nil {
		return err
	}
	return fileTransaction(s.db.WithContext(ctx), func(tx *gorm.DB) error {
		var cfg model.TgFileConfig
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND bot_record_id = ?", owner, in.BotRecordID).Take(&cfg).Error; err != nil {
			return fileResult(err)
		}
		if !slices.Contains(cfg.AdminIDs, in.UserID) {
			return nil
		}
		cfg.AdminIDs = slices.DeleteFunc(cfg.AdminIDs, func(id string) bool { return id == in.UserID })
		if err := mutationResult(tx.Model(&cfg).Select("AdminIDs").UpdateColumns(&cfg)); err != nil {
			return err
		}
		return removeUnusedUploadProfile(tx, owner, in.BotRecordID, in.UserID)
	})
}
