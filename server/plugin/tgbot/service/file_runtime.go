package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	errFileWebhook      = errors.New("该 Bot 已启用 Webhook。请先在原服务停用 Webhook，再开启接收")
	errFileSubscription = errors.New("该 Bot 的更新订阅不完整，请在原服务中同时启用 message 和 callback_query")
	errFileReceiver     = errors.New("该 Bot 已在 VaultDash 的其他配置中开启接收，请先关闭原接收器")
	errFilePolling      = errors.New("该 Bot 的 getUpdates 轮询发生冲突，请检查并停止其他轮询程序后重试")
	errFileProbe        = errors.New("暂时无法核验接收状态，请检查本地 Bot API 服务和 Bot Token")
)

func (s *TgBotService) pollingAvailable(ctx context.Context, token string) error {
	hook, code := telegramCall[struct {
		URL     *string  `json:"url"`
		Allowed []string `json:"allowed_updates"`
	}](ctx, s.client, token, "getWebhookInfo", nil)
	if code != http.StatusOK || hook.URL == nil {
		return errFileProbe
	}
	if *hook.URL != "" {
		return errFileWebhook
	}
	if len(hook.Allowed) > 0 && (!slices.Contains(hook.Allowed, "message") || !slices.Contains(hook.Allowed, "callback_query")) {
		return errFileSubscription
	}
	return nil
}

func (s *TgBotService) UpdateTgFileConfig(ctx context.Context, owner uint, in request.TgFileConfigReq) (model.TgFileConfig, error) {
	cfg, err := s.GetTgFileConfig(ctx, owner, in.BotRecordID)
	if err != nil {
		return cfg, err
	}
	bot, err := s.findBot(ctx, owner, in.BotRecordID)
	if err != nil {
		return cfg, err
	}
	db := s.db.WithContext(ctx)
	for _, id := range in.AdminIDs {
		if !validTelegramNumber(id) {
			return cfg, errors.New("请填写 Telegram 管理员数字 ID")
		}
	}
	if err = validateRequiredChat(db, owner, in.RequiredChatID); err != nil {
		return cfg, err
	}
	if in.Enabled {
		if !validUsername.MatchString(bot.Username) || in.DefaultWarehouseID == 0 {
			return cfg, errors.New("请先同步 Bot 用户名并选择默认仓库")
		}
		id, raw, e := s.openToken(bot.SealedToken)
		defer clear(raw)
		if e != nil || id != bot.BotID {
			return cfg, errToken
		}
		if err = s.pollingAvailable(ctx, string(raw)); err != nil {
			return cfg, err
		}
		if err = s.VerifyTgWarehouse(ctx, owner, in.DefaultWarehouseID); err != nil {
			return cfg, err
		}
	}
	err = fileTransaction(db, func(tx *gorm.DB) error {
		var live model.TgBot
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND sealed_token = ?", bot.ID, owner, bot.SealedToken).Select("id").First(&live).Error; e != nil {
			return fileResult(e)
		}
		if in.DefaultWarehouseID != 0 {
			var warehouse model.TgWarehouse
			if tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ? AND bot_record_id = ? AND enabled = ?", in.DefaultWarehouseID, owner, bot.ID, true).First(&warehouse).Error != nil {
				return errWarehouse
			}
		}
		var latest model.TgFileConfig
		found := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("bot_record_id = ? AND owner_id = ?", bot.ID, owner).Limit(1).Find(&latest)
		if found.Error != nil {
			return errStorage
		}
		if found.RowsAffected > 0 {
			cfg = latest
		}
		if in.AdminIDs != nil {
			if in.PreviousAdminIDs != nil && !slices.Equal(cfg.AdminIDs, in.PreviousAdminIDs) {
				return errors.New("上传管理员已变更，请重新打开设置后再编辑")
			}
			for _, id := range cfg.AdminIDs {
				if !slices.Contains(in.AdminIDs, id) {
					if e := removeUnusedUploadProfile(tx, owner, bot.ID, id); e != nil {
						return e
					}
				}
			}
			cfg.AdminIDs = in.AdminIDs
			if e := ensureUploadProfiles(tx, cfg); e != nil {
				return errStorage
			}
			if len(cfg.AdminIDs) > 0 {
				if e := tx.Where("owner_id = ? AND bot_record_id = ? AND user_id IN ?", owner, bot.ID, cfg.AdminIDs).Delete(&model.TgUploadApplication{}).Error; e != nil {
					return errStorage
				}
			}
		}
		cfg.DefaultWarehouseID, cfg.AutoCollect = in.DefaultWarehouseID, in.AutoCollect
		cfg.Mode, cfg.Protect, cfg.RequiredChatID = in.Mode, in.Protect, in.RequiredChatID
		cfg.ExpireHours, cfg.MaxClaims = in.ExpireHours, in.MaxClaims
		cfg.LastError = ""
		if in.Enabled {
			if !cfg.Enabled {
				// 重开保留已确认的队列位置，重新编号仍需核验两次队首。
				now := time.Now().UTC()
				cfg.StartedAt = &now
			}
			var receivers int64
			if tx.Model(&model.TgFileConfig{}).Where("active_bot_id = ? AND bot_record_id <> ?", bot.BotID, bot.ID).Count(&receivers).Error != nil {
				return errStorage
			}
			if receivers != 0 {
				return errFileReceiver
			}
			cfg.ActiveBotID = &bot.BotID
			cfg.Status = "starting"
			if in.SyncCommands {
				cfg.CommandStatus = "pending"
			}
		} else {
			cfg.ActiveBotID = nil
			cfg.Status = "stopped"
			if cfg.CommandStatus == "pending" {
				cfg.CommandStatus = ""
			}
		}
		cfg.Enabled = in.Enabled
		// 已存在的租约由原进程主动释放或过期。新设置不会同时启动第二个接收器。
		if e := tx.Save(&cfg).Error; e != nil {
			return errStorage
		}
		return loadAdminProfiles(tx, &cfg)
	})
	return cfg, err
}

// RunFileReceivers 按持久化开关恢复接收器。关停、配置变化和租约丢失会取消在途 HTTP 请求。
func (s *TgBotService) RunFileReceivers(ctx context.Context) {
	const leaseLength = 30 * time.Second
	type worker struct {
		stop     context.CancelFunc
		done     chan struct{}
		revision time.Time
		lease    string
	}
	live := make(map[uint]worker)
	defer func() {
		for _, w := range live {
			w.stop()
		}
	}()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		now := time.Now().UTC()
		until := now.Add(leaseLength)
		db := s.db.WithContext(ctx)
		var configs []model.TgFileConfig
		// 数据库不可用时主动放弃本进程的任务，不依赖过期的权限或续租结果。
		if db.Where("enabled = ?", true).Find(&configs).Error != nil {
			configs = nil
		}
		active := map[uint]bool{}
		for _, cfg := range configs {
			active[cfg.ID] = true
			if w, ok := live[cfg.ID]; ok {
				select {
				case <-w.done:
					delete(live, cfg.ID)
				default:
					if cfg.Lease != w.lease || !cfg.UpdatedAt.Equal(w.revision) {
						w.stop()
						continue
					}
					if cfg.LeaseUntil == nil || cfg.LeaseUntil.Before(now.Add(18*time.Second)) {
						if db.Model(&model.TgFileConfig{}).Where("id = ? AND lease = ? AND enabled = ? AND lease_until > ?", cfg.ID, w.lease, true, now).UpdateColumn("lease_until", until).RowsAffected != 1 {
							w.stop()
						}
					}
					continue
				}
			}
			if cfg.LeaseUntil != nil && cfg.LeaseUntil.After(now) {
				continue
			}
			lease := randomFileCode()
			if db.Model(&model.TgFileConfig{}).Where("id = ? AND enabled = ? AND updated_at = ? AND (lease_until IS NULL OR lease_until <= ?)", cfg.ID, true, cfg.UpdatedAt, now).UpdateColumns(map[string]any{"lease": lease, "lease_until": until, "status": "starting"}).RowsAffected != 1 {
				continue
			}
			cfg.Lease = lease
			remote, cancel := context.WithCancel(ctx)
			w := worker{cancel, make(chan struct{}), cfg.UpdatedAt, lease}
			live[cfg.ID] = w
			go func() {
				defer close(w.done)
				defer cancel()
				defer s.db.Model(&model.TgFileConfig{}).Where("id = ? AND lease = ?", cfg.ID, lease).UpdateColumns(map[string]any{"lease": "", "lease_until": nil})
				s.receiveFiles(remote, cfg)
			}()
		}
		for id, w := range live {
			if !active[id] {
				w.stop()
				select {
				case <-w.done:
					delete(live, id)
				default:
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func waitFile(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (s *TgBotService) fileLease(ctx context.Context, cfg model.TgFileConfig) *gorm.DB {
	return fileLeaseQuery(s.db.WithContext(ctx), cfg)
}

func fileLeaseQuery(db *gorm.DB, cfg model.TgFileConfig) *gorm.DB {
	return db.Model(&model.TgFileConfig{}).Where("id = ? AND owner_id = ? AND bot_record_id = ? AND lease = ? AND enabled = ? AND updated_at = ? AND lease_until > ?", cfg.ID, cfg.OwnerID, cfg.BotRecordID, cfg.Lease, true, cfg.UpdatedAt, time.Now().UTC())
}

func (s *TgBotService) receiveFiles(ctx context.Context, cfg model.TgFileConfig) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	fail := func(status, reason string) {
		s.fileLease(ctx, cfg).UpdateColumns(map[string]any{"status": status, "last_error": reason, "enabled": false, "active_bot_id": nil})
	}
	bot, err := s.findBot(ctx, cfg.OwnerID, cfg.BotRecordID)
	if err != nil {
		return
	}
	id, raw, err := s.openToken(bot.SealedToken)
	defer clear(raw)
	if err != nil || id != bot.BotID {
		fail("error", "请重新检测或更换 Bot Token")
		return
	}
	token := string(raw)
	for ctx.Err() == nil {
		err = s.pollingAvailable(ctx, token)
		if err == nil {
			break
		}
		if errors.Is(err, errFileWebhook) || errors.Is(err, errFileSubscription) {
			fail("conflict", err.Error())
			return
		}
		if s.fileLease(ctx, cfg).UpdateColumns(map[string]any{"status": "error", "last_error": "暂时无法核验 Webhook，稍后重试"}).RowsAffected != 1 || !waitFile(ctx, 15*time.Second) {
			return
		}
	}
	// 收录、发送和上传者资料同步独立运行，互不阻塞。
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	workers.Go(func() { s.runFileUploaders(ctx, bot, token) })
	snapshot := cfg
	workers.Go(func() { s.runCommentLinks(ctx, bot, snapshot, token) })
	workers.Go(func() { s.runCommentNotices(ctx, bot, snapshot, token) })
	workers.Go(func() {
		pace := make(fileDeliveryPace)
		for waitFile(ctx, time.Second) {
			if err := s.processFileDeliveries(ctx, bot, snapshot, token, pace); err != nil && !waitFile(ctx, 3*time.Second) {
				return
			}
		}
	})
	var previousHead int64
	for ctx.Err() == nil {
		params := map[string]any{"timeout": 3, "limit": 50}
		if cfg.Offset > 0 && previousHead == 0 {
			params["offset"] = cfg.Offset
		}
		batch, code, retry := fileCall[[]json.RawMessage](ctx, s.client, token, "getUpdates", params)
		switch code {
		case http.StatusConflict:
			// 轮询过程中可能刚启用 Webhook，重新核验后再给出原因。
			conflict := s.pollingAvailable(ctx, token)
			if conflict == nil {
				conflict = errFilePolling
			} else if errors.Is(conflict, errFileProbe) {
				conflict = errors.New("该 Bot 轮询冲突，暂时无法核验 Webhook，请检查已有接收服务后重试")
			}
			fail("conflict", conflict.Error())
			return
		case http.StatusUnauthorized, http.StatusNotFound:
			fail("error", "Bot 身份验证失败，请检查 Token")
			return
		case http.StatusOK:
			// 本地 Bot API 重建队列后可能重新编号。旧 offset 超过队尾时，
			// getUpdates 会返回队首。省略 offset 再核对一次，避免重放单次旧响应。
			// 仅调整内存位置与代次。首条处理成功后一起持久化，提交失败重启仍用同一代去重。
			head := earlierQueueHead(cfg.Offset, batch)
			if head != 0 {
				if head != previousHead {
					previousHead = head
					continue
				}
				cfg.Offset = head
				cfg.QueueEpoch++
			}
			previousHead = 0
			err = s.processFileBatch(ctx, bot, &cfg, token, batch)
		default:
			err = errGroupBusy
		}
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			var limit telegramRateLimit
			if errors.As(err, &limit) {
				retry = max(retry, int(limit))
			}
			if s.fileLease(ctx, cfg).UpdateColumns(map[string]any{"status": "error", "last_error": "消息处理暂时失败，正在重试"}).RowsAffected != 1 || !waitFile(ctx, time.Duration(max(5, retry))*time.Second) {
				return
			}
			continue
		}
		if s.fileLease(ctx, cfg).UpdateColumns(map[string]any{"status": "running", "last_error": "", "last_active_at": time.Now().UTC()}).RowsAffected != 1 {
			return
		}
		// 只有用户主动请求且已成功轮询，才替换此 Bot 的命令。重启不重复覆盖菜单。
		if cfg.CommandStatus == "pending" {
			cfg.CommandStatus = s.syncFileCommands(ctx, token)
			if s.fileLease(ctx, cfg).UpdateColumn("command_status", cfg.CommandStatus).RowsAffected != 1 {
				return
			}
		}
	}
}

// 只处理整批编号都早于上次已处理消息的情况。正常的重叠批次仍由 processFileBatch 去重。
func earlierQueueHead(offset int64, batch []json.RawMessage) int64 {
	if offset <= 1 || len(batch) == 0 {
		return 0
	}
	var head, last int64
	for _, raw := range batch {
		var u struct {
			UpdateID int64 `json:"update_id"`
		}
		if json.Unmarshal(raw, &u) != nil || u.UpdateID <= last || u.UpdateID >= offset-1 {
			return 0
		}
		if head == 0 {
			head = u.UpdateID
		}
		last = u.UpdateID
	}
	return head
}

func (s *TgBotService) processFileBatch(ctx context.Context, bot model.TgBot, cfg *model.TgFileConfig, token string, batch []json.RawMessage) error {
	postChannels := make(map[int64]bool)
	for _, raw := range batch {
		var u fileUpdate
		if json.Unmarshal(raw, &u) != nil {
			return errors.New("消息格式异常")
		}
		if u.UpdateID < cfg.Offset {
			continue
		}
		// 复用逐条租约核验读取最新授权，让审批生效时无需中断轮询或正在发送的任务。
		var current model.TgFileConfig
		if s.fileLease(ctx, *cfg).Select("admin_ids").Take(&current).Error != nil {
			return errStorage
		}
		cfg.AdminIDs = current.AdminIDs
		var post *chatEvent
		// 忽略启用前已积压的历史消息，不让旧私聊或群消息意外入库。
		if u.ChannelPost != nil || u.EditedPost != nil {
			// 频道只记录帖子编号并补查遗漏的邀请，不进入文件收录或领取流程。
			post = u.ChannelPost
			if post == nil {
				post = u.EditedPost
			}
			if chat := post.Chat; chat.Type == "channel" && chat.ID < 0 {
				postChannels[chat.ID] = true
			}
		} else if u.Message != nil && u.Message.AutomaticForward {
			if err := s.recordPublishForward(ctx, bot, u.Message); err != nil {
				return err
			}
		} else if u.Message == nil || cfg.StartedAt == nil || u.Message.Date >= cfg.StartedAt.Unix() {
			if u.Membership != nil && u.Membership.Chat.isSupportedChat() {
				_, _ = s.VerifyTgBotGroup(ctx, bot.OwnerID, bot.ID, strconv.FormatInt(u.Membership.Chat.ID, 10))
			}
			handled, err := s.handlePublishComment(ctx, bot, u)
			if !handled && err == nil {
				handled, err = s.handleFileDelivery(ctx, bot, *cfg, token, u)
			}
			if err != nil {
				return err
			}
			if !handled {
				if err = s.handleFileIntake(ctx, bot, *cfg, token, u); err != nil {
					return err
				}
			}
		}
		// 先持久化业务结果，再提交 offset。新轮询才会确认上批更新。
		if err := commitFileUpdate(s.db.WithContext(ctx), *cfg, u.UpdateID+1, post); err != nil {
			return err
		}
		cfg.Offset = u.UpdateID + 1
	}
	if err := s.flushFileIntake(ctx, bot, *cfg, token); err != nil {
		return err
	}
	if len(postChannels) > 0 {
		s.discoverPostChannels(ctx, bot, postChannels)
	}
	return nil
}

// 帖子和接收位置一起提交。租约失效或任一写入失败时，下次仍从同一条更新重试。
func commitFileUpdate(db *gorm.DB, cfg model.TgFileConfig, next int64, post *chatEvent) error {
	advance := func(tx *gorm.DB) error {
		result := fileLeaseQuery(tx, cfg).UpdateColumns(map[string]any{"next_update": next, "queue_epoch": cfg.QueueEpoch})
		if result.Error != nil || result.RowsAffected != 1 {
			return errStorage
		}
		return nil
	}
	if post == nil {
		return advance(db)
	}
	return fileTransaction(db, func(tx *gorm.DB) error {
		if err := rememberChannelPost(tx, cfg, post); err != nil {
			return err
		}
		return advance(tx)
	})
}

// 一批帖子共用补查时限。已核验的频道由身份更新或列表同步刷新权限。
func (s *TgBotService) discoverPostChannels(ctx context.Context, bot model.TgBot, ids map[int64]bool) {
	remote, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	for id := range ids {
		chat := strconv.FormatInt(id, 10)
		var count int64
		if err := s.db.WithContext(remote).Model(&model.TgBotGroup{}).Where("bot_record_id = ? AND chat_id = ?", bot.ID, chat).Count(&count).Error; err != nil {
			return
		}
		if count == 0 {
			// 本次未核验成功的频道可由下一批帖子再次触发。
			_, _ = s.VerifyTgBotGroup(remote, bot.OwnerID, bot.ID, chat)
		}
	}
}
