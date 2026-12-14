package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	res "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"gorm.io/gorm"
)

// UploadActor 来自后台登录身份或独立内网上传入口，不能由请求体指定。
type UploadActor struct{ OwnerID, KeyID, WarehouseID uint }

var errUploadAccess = errors.New("没有此仓库或上传任务的访问权限")

func (a UploadActor) tasks(db *gorm.DB) *gorm.DB {
	q := db.Model(&model.TgUploadTask{}).Where("telegram_upload_tasks.owner_id = ?", a.OwnerID)
	if a.KeyID != 0 {
		q = q.Where("telegram_upload_tasks.key_id = ? AND telegram_upload_tasks.warehouse_id = ?", a.KeyID, a.WarehouseID)
	}
	return q
}
func (a UploadActor) valid(db *gorm.DB, warehouse uint) bool {
	if a.OwnerID == 0 || warehouse == 0 {
		return false
	}
	if a.KeyID == 0 {
		return true
	}
	var count int64
	return a.WarehouseID == warehouse && db.Model(&model.TgUploadKey{}).Where("id = ? AND owner_id = ? AND warehouse_id = ? AND revoked_at IS NULL", a.KeyID, a.OwnerID, warehouse).Count(&count).Error == nil && count == 1
}
func checkWarehouseUploads(tx *gorm.DB, w model.TgWarehouse) error {
	var n int64
	if tx.Model(&model.TgUploadTask{}).Where("warehouse_id = ? AND status NOT IN ?", w.ID, []string{"cancelled", "success"}).Count(&n).Error != nil {
		return errStorage
	}
	if n > 0 {
		return errors.New("请先完成或取消仓库的上传任务")
	}
	return fileResult(tx.Model(&model.TgUploadKey{}).Where("warehouse_id = ? AND owner_id = ? AND revoked_at IS NULL", w.ID, w.OwnerID).Update("revoked_at", time.Now().UTC()).Error)
}
func privatePrefix(s string) (netip.Prefix, bool) {
	p, e := netip.ParsePrefix(s)
	if e != nil {
		ip, err := netip.ParseAddr(s)
		if err != nil || ip.Zone() != "" {
			return p, false
		}
		ip = ip.Unmap()
		p = netip.PrefixFrom(ip, ip.BitLen())
	}
	p = p.Masked()
	for _, allowed := range []string{"127.0.0.0/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"} {
		subnet := netip.MustParsePrefix(allowed)
		if subnet.Contains(p.Addr()) && subnet.Bits() <= p.Bits() {
			return p, true
		}
	}
	return p, false
}
func (s *TgBotService) CreateTgUploadKey(ctx context.Context, owner uint, in request.TgUploadKeyReq) error {
	db := s.db.WithContext(ctx)
	var w model.TgWarehouse
	if db.Where("owner_id = ? AND id = ? AND enabled = ?", owner, in.WarehouseID, true).Take(&w).Error != nil {
		return errUploadAccess
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || tokenInText.MatchString(name) || len(in.AllowedIPs) == 0 {
		return errors.New("请填写接口名称和允许调用的内网 IP")
	}
	if raw, err := hex.DecodeString(in.Digest); err != nil || len(raw) != sha256.Size {
		return errors.New("调用密钥摘要无效")
	}
	for i, ip := range in.AllowedIPs {
		p, ok := privatePrefix(strings.TrimSpace(ip))
		if !ok {
			return errors.New("只允许本机、内网 IP 或内网 CIDR 网段")
		}
		in.AllowedIPs[i] = p.String()
	}
	key := model.TgUploadKey{OwnerID: owner, WarehouseID: w.ID, BotRecordID: w.BotRecordID, Name: name, Digest: strings.ToLower(in.Digest), AllowedIPs: in.AllowedIPs}
	return fileResult(db.Create(&key).Error)
}
func (s *TgBotService) RevokeTgUploadKey(ctx context.Context, owner, id uint) error {
	return mutationResult(s.db.WithContext(ctx).Model(&model.TgUploadKey{}).Where("owner_id = ? AND id = ? AND revoked_at IS NULL", owner, id).Update("revoked_at", time.Now().UTC()))
}
func (s *TgBotService) GetTgUploadKeyList(ctx context.Context, owner uint, q request.TgFileSearch) ([]res.TgUploadKeyInfo, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_upload_keys", owner, q, "telegram_upload_keys.name", "w.name").Joins("LEFT JOIN telegram_warehouses w ON w.id = telegram_upload_keys.warehouse_id AND w.owner_id = telegram_upload_keys.owner_id AND w.bot_record_id = telegram_upload_keys.bot_record_id")
	if q.Status == "revoked" {
		db = db.Where("revoked_at IS NOT NULL")
	} else {
		db = db.Where("revoked_at IS NULL")
	}
	rows, total, err := filePage[res.TgUploadKeyInfo](db, "telegram_upload_keys.*, w.name AS warehouse_name, w.chat_id AS warehouse_chat_id", "telegram_upload_keys.id DESC", q)
	if err != nil {
		return nil, 0, err
	}
	profiles := chatProfiles{}
	for _, row := range rows {
		profiles.add(row.BotRecordID, row.WarehouseChatID)
	}
	if err := profiles.load(s.db.WithContext(ctx), owner); err != nil {
		return nil, 0, err
	}
	for i := range rows {
		rows[i].Group = profiles[chatKey{rows[i].BotRecordID, rows[i].WarehouseChatID}]
	}
	return rows, total, nil
}
func (s *TgBotService) GetTgUploadCallList(ctx context.Context, owner uint, q request.TgFileSearch) ([]model.TgUploadCall, int64, error) {
	db := fileQuery(s.db.WithContext(ctx), "telegram_upload_calls", owner, q, "action", "address")
	if q.KeyID != 0 {
		db = db.Where("key_id = ?", q.KeyID)
	}
	return filePage[model.TgUploadCall](db, "*", "id DESC", q)
}
func (s *TgBotService) AuthorizeUpload(ctx context.Context, secret string, ip netip.Addr) (model.TgUploadKey, bool) {
	var key model.TgUploadKey
	if !strings.HasPrefix(secret, "vd_") || len(secret) != 67 || (!ip.IsPrivate() && !ip.IsLoopback()) {
		return key, false
	}
	digest := sha256.Sum256([]byte(secret))
	db := s.db.WithContext(ctx)
	if db.Where("digest = ? AND revoked_at IS NULL", hex.EncodeToString(digest[:])).Limit(1).Find(&key).Error != nil || key.ID == 0 {
		return key, false
	}
	for _, candidate := range key.AllowedIPs {
		if p, ok := privatePrefix(candidate); ok && p.Contains(ip) {
			return key, true
		}
	}
	return key, false
}
func (s *TgBotService) RecordUploadCall(key model.TgUploadKey, ip, action string, success bool) {
	if key.ID == 0 {
		return
	}
	now := time.Now().UTC()
	s.db.Create(&model.TgUploadCall{OwnerID: key.OwnerID, BotRecordID: key.BotRecordID, KeyID: key.ID, Address: ip, Action: action, Success: success, CreatedAt: now})
	if success {
		s.db.Model(&key).UpdateColumn("last_used_at", now)
	}
}
