package service

import (
	"encoding/json"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestPublishChatProfilesFollowSync(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	target := f.target("-201", false)
	require.NoError(t, f.s.SubmitTgPublish(ctx, 10, f.submit(target.ID)))
	old := f.task(target.ID)
	require.Equal(t, target.Title, old.TargetTitle)
	require.NoError(t, db.Model(&model.TgBotGroup{}).Where("bot_record_id = ? AND chat_id = ?", f.bot.ID, target.ChatID).Updates(map[string]any{"type": "channel", "title": "更新后的频道", "avatar": []byte("photo"), "avatar_status": "ready", "avatar_key": "hidden-reference"}).Error)
	require.NoError(t, db.Create(&model.TgBotGroup{BotRecordID: f.bot.ID, ChatID: target.DiscussionID, Title: "全新讨论组", Type: "supergroup", AvatarStatus: "none"}).Error)
	q := request.TgFileSearch{BotRecordID: f.bot.ID}
	q.Page, q.PageSize, q.Keyword = 1, 10, "全新讨论组"
	targets, n, err := f.s.GetTgPublishTargetList(ctx, 10, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Len(t, targets, 1)
	require.Equal(t, "更新后的频道", targets[0].Title)
	require.Equal(t, "全新讨论组", targets[0].DiscussionTitle)
	require.NotNil(t, targets[0].Group)
	require.NotNil(t, targets[0].Discussion)
	require.Equal(t, []byte("photo"), targets[0].Group.Avatar)
	require.Equal(t, "none", targets[0].Discussion.AvatarStatus)
	data, err := json.Marshal(targets[0].Group)
	require.NoError(t, err)
	require.JSONEq(t, `{"chatId":"-201","title":"更新后的频道","type":"channel","avatar":"cGhvdG8=","avatarStatus":"ready"}`, string(data))
	q.Keyword = "更新后的频道"
	rules, n, err := f.s.GetTgPublishRuleList(ctx, 10, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Len(t, rules, 1)
	require.Equal(t, targets[0].Group, rules[0].Group)
	require.Equal(t, targets[0].Title, rules[0].TargetTitle)
	tasks, n, err := f.s.GetTgPublishTaskList(ctx, 10, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Len(t, tasks, 1)
	require.Equal(t, targets[0].Group, tasks[0].Group)
	require.Equal(t, targets[0].Discussion, tasks[0].Discussion)
	require.Equal(t, old.TargetTitle, tasks[0].TargetTitle)
	require.Equal(t, old, f.task(target.ID))
	preview := f.plan()
	require.Len(t, preview.Routes, 1)
	route := preview.Routes[0]
	require.Equal(t, targets[0].Title, route.TargetTitle)
	require.Equal(t, targets[0].DiscussionTitle, route.DiscussionTitle)
	require.Equal(t, targets[0].Group, route.Group)
	require.Equal(t, targets[0].Discussion, route.Discussion)
	options, err := draftTargets(db, model.TgFileDraft{OwnerID: 10, BotRecordID: f.bot.ID})
	require.NoError(t, err)
	require.Len(t, options, 1)
	require.Equal(t, route.TargetTitle, options[0].Title)
	require.NoError(t, db.Model(&model.TgBotGroup{}).Where("bot_record_id = ? AND chat_id = ?", f.bot.ID, target.ChatID).Updates(map[string]any{"avatar": nil, "avatar_status": "none"}).Error)
	cleared := f.plan()
	require.Equal(t, preview.Version, cleared.Version)
	require.Empty(t, cleared.Routes[0].Group.Avatar)
	require.NoError(t, db.Where("bot_record_id = ? AND chat_id = ?", f.bot.ID, target.ChatID).Delete(&model.TgBotGroup{}).Error)
	missing := f.plan()
	require.Nil(t, missing.Routes[0].Group)
	require.Equal(t, target.Title, missing.Routes[0].TargetTitle)
	_, n, err = f.s.GetTgPublishTargetList(ctx, 11, q)
	require.NoError(t, err)
	require.Zero(t, n)
}

func TestChatProfilesMatchBotAndOwner(t *testing.T) {
	f := newPublisher(t)
	db := f.s.db
	other := model.TgBot{OwnerID: 10, BotID: "4332", Name: "另一个 Bot", SealedToken: []byte("test")}
	foreign := model.TgBot{OwnerID: 11, BotID: "4333", Name: "另一个用户", SealedToken: []byte("test")}
	require.NoError(t, db.Create(&other).Error)
	require.NoError(t, db.Create(&foreign).Error)
	profiles := chatProfiles{}
	for _, b := range []model.TgBot{f.bot, other, foreign} {
		require.NoError(t, db.Create(&model.TgBotGroup{BotRecordID: b.ID, ChatID: "-808", Title: b.Name, Type: "group", Avatar: []byte(b.BotID)}).Error)
		profiles.add(b.ID, "-808", "")
	}
	require.NoError(t, profiles.load(db, 10))
	require.Len(t, profiles, 3)
	require.Equal(t, []byte(f.bot.BotID), profiles[chatKey{f.bot.ID, "-808"}].Avatar)
	require.Equal(t, []byte(other.BotID), profiles[chatKey{other.ID, "-808"}].Avatar)
	require.Nil(t, profiles[chatKey{foreign.ID, "-808"}])
}

func TestFileChatProfilesKeepWarehouseAlias(t *testing.T) {
	f := newPublisher(t)
	ctx, db := t.Context(), f.s.db
	warehouse := model.TgBotGroup{BotRecordID: f.bot.ID, ChatID: f.warehouse.ChatID, Type: "supergroup", Title: "更名后的私密群", Avatar: []byte("warehouse"), AvatarStatus: "ready"}
	channel := model.TgBotGroup{BotRecordID: f.bot.ID, ChatID: "-1009876543210", Type: "channel", Title: "领取前加入频道", AvatarStatus: "none"}
	require.NoError(t, db.Create(&warehouse).Error)
	require.NoError(t, db.Create(&channel).Error)
	require.NoError(t, db.Create(&model.TgUploadKey{OwnerID: 10, BotRecordID: f.bot.ID, WarehouseID: f.warehouse.ID, Name: "相册", Digest: randomFileCode()}).Error)
	_, err := f.s.CreateTgShare(ctx, 10, request.TgShareReq{ResourceID: f.r.ID, Enabled: true, Mode: "all", RequiredChatID: channel.ChatID})
	require.NoError(t, err)
	q := request.TgFileSearch{BotRecordID: f.bot.ID, Status: "enabled"}
	q.Page, q.PageSize, q.Keyword = 1, 10, warehouse.Title
	warehouses, n, err := f.s.GetTgWarehouseList(ctx, 10, q)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Len(t, warehouses, 1)
	require.Equal(t, f.warehouse.Name, warehouses[0].Name)
	require.NotNil(t, warehouses[0].Group)
	require.Equal(t, warehouse.Title, warehouses[0].Group.Title)
	q.Keyword = ""
	keys, _, err := f.s.GetTgUploadKeyList(ctx, 10, q)
	require.NoError(t, err)
	require.Len(t, keys, 1)
	require.NotNil(t, keys[0].Group)
	require.Equal(t, f.warehouse.Name, keys[0].WarehouseName)
	require.Equal(t, warehouse.Avatar, keys[0].Group.Avatar)
	shares, _, err := f.s.GetTgShareList(ctx, 10, q)
	require.NoError(t, err)
	require.Len(t, shares, 1)
	require.NotNil(t, shares[0].RequiredGroup)
	require.Equal(t, channel.Title, shares[0].RequiredGroup.Title)
	require.Equal(t, channel.AvatarStatus, shares[0].RequiredGroup.AvatarStatus)
	require.Empty(t, f.calls)
}
