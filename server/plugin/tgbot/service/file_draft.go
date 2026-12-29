package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 一批消息只更新同一条进度提示。自动相册等待安静期，跨多次 getUpdates 合并。
func (s *TgBotService) flushFileIntake(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string) error {
	var drafts []model.TgFileDraft
	db := s.db.WithContext(ctx)
	enabled := db.Model(&model.TgWarehouse{}).Select("id").Where("owner_id = ? AND bot_record_id = ? AND enabled = ?", bot.OwnerID, bot.ID, true)
	if db.Where("owner_id = ? AND bot_record_id = ? AND warehouse_id IN (?) AND (displayed_at IS NULL OR displayed_at < updated_at)", bot.OwnerID, bot.ID, enabled).Find(&drafts).Error != nil {
		return errStorage
	}
	for _, d := range drafts {
		if !slices.Contains(cfg.AdminIDs, d.UserID) {
			continue
		}
		if d.Album == "" {
			if err := s.showDraft(ctx, token, d, false); err != nil {
				return err
			}
			continue
		}
		if time.Since(d.UpdatedAt) >= 2*time.Second {
			if err := s.finishDraft(ctx, bot, cfg, token, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *TgBotService) showDraft(ctx context.Context, token string, d model.TgFileDraft, preview bool) error {
	db := s.db.WithContext(ctx)
	var r model.TgResource
	if err := db.Where("id = ? AND owner_id = ?", d.ResourceID, d.OwnerID).Take(&r).Error; err != nil {
		return fileResult(err)
	}
	text := fileSummary(r, "已收录")
	private := privatePublishDraft(d)
	if preview {
		var items []model.TgResourceItem
		if db.Where("owner_id = ? AND resource_id = ?", d.OwnerID, r.ID).Order("position").Limit(31).Find(&items).Error != nil {
			return errStorage
		}
		photo := 0
		for i, item := range items {
			if i == 30 {
				text += "\n其余内容可在后台查看。"
				break
			}
			label := fileLabel(item)
			if private {
				label = fileShort(label, 28)
				if d.PublishMainPhotoCount > 0 && publishKind(item) == "photo" {
					photo++
					if photo <= d.PublishMainPhotoCount {
						label = "主图 · " + label
					} else {
						label = "内容 · " + label
					}
				}
			}
			text += fmt.Sprintf("\n%d　%s", i+1, html.EscapeString(label))
		}
	} else if d.AppendTo != 0 {
		text += "\n保存后会更新原合集，所有指向该合集的分享链接都将使用新目录。"
	} else {
		text += "\n请发送文件、图片、视频或文字。全部发送后，点击保存合集。"
	}
	key := func(label, cmd string) fileButton { return fileAction(label, fmt.Sprintf("in:%s:%d", cmd, d.ID)) }
	keys := fileKeys{{key("查看目录", "preview")}}
	if d.AppendTo == 0 {
		keys[0] = append(keys[0], key("编辑标题", "title"))
		if d.Album == "" {
			cats, err := draftCategories(db, d, r)
			if err != nil {
				return err
			}
			if len(cats.options) > 0 {
				text += "\n分类　" + cats.labels()
			}
			if private {
				summary, err := draftPublishSummary(db, d, cats.ids)
				if err != nil {
					return err
				}
				text += summary
				keys = append(keys, []fileButton{key("主帖图片", "photos"), key("主帖文案", "caption")})
				row := []fileButton{key("发布目标", "to.0")}
				if len(cats.options) > 0 {
					row = append(row, key("选择分类", "cats.0"))
				}
				keys = append(keys, append(row, key("仅入库", "store")))
			} else if len(cats.options) > 0 {
				if len(cats.ids) > 0 {
					text += "\n保存合集会触发匹配的自动发布订阅。仅入库仍会生成分享链接。"
				}
				keys = append(keys, []fileButton{key("选择分类", "cats.0"), key("仅入库", "store")})
			}
		}
	}
	keys = append(keys, []fileButton{key("取消收录", "cancel"), key("保存合集", "done")})
	return s.displayDraft(ctx, token, d, text, keys)
}

func (s *TgBotService) displayDraft(ctx context.Context, token string, d model.TgFileDraft, text string, keys fileKeys) error {
	id := s.fileNotice(ctx, token, d.SourceChatID, d.NoticeID, text, keys)
	changes := map[string]any{"displayed_at": d.UpdatedAt}
	if id != 0 {
		changes["notice_id"] = id
	}
	return fileResult(s.db.WithContext(ctx).Model(&d).UpdateColumns(changes).Error)
}

func (s *TgBotService) finishDraft(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string, d model.TgFileDraft) error {
	return s.saveDraft(ctx, bot, cfg, token, d, true)
}

func (s *TgBotService) saveDraft(ctx context.Context, bot model.TgBot, cfg model.TgFileConfig, token string, d model.TgFileDraft, automatic bool) error {
	db := s.db.WithContext(ctx)
	var r model.TgResource
	var share model.TgShare
	// 跨批次或服务重启后，保存前重新确认仓库和授权状态。
	var warehouse model.TgWarehouse
	if db.Where("id = ? AND owner_id = ? AND bot_record_id = ? AND enabled = ?", d.WarehouseID, bot.OwnerID, bot.ID, true).Limit(1).Find(&warehouse).Error != nil {
		return errStorage
	}
	if warehouse.ID == 0 {
		return nil
	}
	if d.SourceChatID == warehouse.ChatID {
		if err := s.checkIntakeTarget(ctx, bot, token, warehouse); err != nil {
			if errors.Is(err, errWarehouse) {
				return nil
			}
			return err
		}
	}
	var empty bool
	var prepared bool
	err := fileTransaction(db, func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("owner_id = ? AND bot_record_id = ? AND id = ? AND status = 'draft'", bot.OwnerID, bot.ID, d.ResourceID).Take(&r).Error; err != nil {
			return fileResult(err)
		}
		var count int64
		if tx.Model(&model.TgResourceItem{}).Where("resource_id = ?", r.ID).Count(&count).Error != nil {
			return errStorage
		}
		if count == 0 {
			empty = true
			if d.Album != "" {
				return deleteResourceIndex(tx, bot.OwnerID, r.ID)
			}
			return nil
		}
		if d.AppendTo != 0 {
			var target model.TgResource
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND warehouse_id = ? AND bot_record_id = ? AND status IN ('ready', 'paused')", d.AppendTo, bot.OwnerID, d.WarehouseID, bot.ID).Take(&target).Error; err != nil {
				return fileResult(err)
			}
			// 追加草稿绑定最初使用的分享 ID，重置和删除后不可借用同合集的其他链接提交。
			if !fileShareCode.MatchString(d.AppendCode) {
				return errShareUnavailable
			}
			if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("resource_id = ? AND owner_id = ? AND bot_record_id = ? AND code = ?", target.ID, bot.OwnerID, bot.ID, d.AppendCode).Limit(1).Find(&share).Error != nil {
				return errStorage
			}
			if share.Code != d.AppendCode {
				return errShareUnavailable
			}
			var oldCount int64
			if tx.Model(&model.TgResourceItem{}).Where("resource_id = ?", target.ID).Count(&oldCount).Error != nil {
				return errStorage
			}
			if tx.Model(&model.TgResourceItem{}).Where("resource_id = ? AND owner_id = ?", r.ID, bot.OwnerID).Updates(map[string]any{"resource_id": target.ID, "position": gorm.Expr("position + ?", oldCount)}).Error != nil {
				return errStorage
			}
			if err := deleteResourceIndex(tx, bot.OwnerID, r.ID); err != nil {
				return err
			}
			r = target
		} else {
			if tx.Delete(&d).Error != nil {
				return errStorage
			}
			r.Status = "ready"
			var err error
			share, err = createDefaultShare(tx, cfg, r.ID)
			if err != nil {
				return err
			}
		}
		if err := updateResourceCounts(tx, &r); err != nil {
			return err
		}
		if err := mutationResult(tx.Model(&r).Select("Status", "FileCount", "TotalSize", "UpdatedAt").Updates(&r)); err != nil {
			return err
		}
		options := draftPublishOptions(d)
		prepared = d.AppendTo == 0 && d.Album == "" && (d.PublishCategoriesSet || strings.Contains(r.Title, "#") || options.TargetIDs != nil || options.MainPhotoCount > 0 || options.Caption != "")
		if prepared {
			var explicit []uint
			if d.PublishCategoriesSet {
				explicit = append([]uint{}, d.PublishCategoryIDs...)
			}
			return prepareUploadPublish(tx, r, explicit, automatic, nil, options)
		}
		return nil
	})
	if errors.Is(err, errShareUnavailable) {
		s.fileNotice(ctx, token, d.SourceChatID, 0, "原分享 ID 已失效，本次追加未合并。请发送 /cancel 取消收录，再使用最新分享 ID 追加。", nil)
		return nil
	}
	if err != nil {
		return err
	}
	if empty {
		if d.Album == "" {
			s.fileNotice(ctx, token, d.SourceChatID, 0, "请先发送文件、图片、视频或文字。", nil)
		}
		return nil
	}
	text := fileSummary(r, "已保存") + "\n分享 ID <code>" + html.EscapeString(share.Code) + "</code>"
	if !automatic {
		text += "\n已仅入库，可在后台「待发布」中编排。"
	} else if prepared {
		var jobs int64
		if publishScope(db.Model(&model.TgPublishTask{}), bot.OwnerID, bot.ID).Where("resource_id = ? AND automatic = ?", r.ID, true).Count(&jobs).Error == nil {
			if jobs > 0 {
				text += fmt.Sprintf("\n已加入 %d 个目标的发布队列。", jobs)
				if d.PublishTargetsSet && int(jobs) < len(d.PublishTargetIDs) {
					text += "其余目标可在后台「待发布」中核对并确认。"
				}
			} else {
				text += "\n未自动发布，可在后台「待发布」中编排。"
			}
		}
	}
	var keys fileKeys
	if url := shareURL(bot.Username, share.Code); url != "" && r.Status == "ready" && canReceiveShare(share) && (share.MaxClaims == 0 || share.Claims < share.MaxClaims) {
		text += "\n\n分享链接\n" + html.EscapeString(url)
		keys = fileKeys{{{"text": "复制链接", "copy_text": map[string]string{"text": url}}, {"text": "预览领取", "url": url}}}
	} else {
		text += "\n可在后台管理分享链接。"
	}
	if s.fileNotice(ctx, token, d.SourceChatID, d.NoticeID, text, keys) == 0 && d.NoticeID != 0 {
		s.fileNotice(ctx, token, d.SourceChatID, 0, strings.TrimSpace(text), keys)
	}
	return nil
}
