package service

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"path"
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	"github.com/stretchr/testify/require"
)

func TestFileUploaderAttribution(t *testing.T) {
	f := newFileFixture(t)
	db, ctx := f.s.db, t.Context()
	start := f.message(1, "/new 群内收录")
	start.Message.From = fileUser{ID: 700, FirstName: "林", LastName: "星", Username: "linxing"}
	f.intake(start)
	f.intake(f.message(2, "第一条"))
	f.intake(f.message(3, "/done"))
	var share model.TgShare
	require.NoError(t, db.First(&share).Error)
	f.cfg.AdminIDs = []string{"700", "701"}
	f.intake(f.privateMessage(4, 701, "/append "+share.Code))
	f.intake(f.privateMessage(5, 701, "第二条"))
	f.intake(f.privateMessage(6, 701, "/done"))
	var count int64
	require.NoError(t, db.Model(&model.TgFileUploader{}).Count(&count).Error)
	require.EqualValues(t, 1, count)
	// 同一 Telegram 用户在另一账号或另一 Bot 下的可见资料不能被串用。
	for _, other := range []model.TgFileUploader{{OwnerID: 11, BotRecordID: f.bot.ID, UserID: "700", Name: "other owner"}, {OwnerID: 10, BotRecordID: f.bot.ID + 1, UserID: "700", Name: "other bot"}} {
		require.NoError(t, db.Create(&other).Error)
	}
	detail, err := f.s.GetTgResource(ctx, 10, share.ResourceID)
	require.NoError(t, err)
	require.Len(t, detail.Items, 2)
	require.Equal(t, "700", detail.Resource.UploaderID)
	require.Equal(t, "林 星", detail.Resource.UploaderName)
	require.Equal(t, "linxing", detail.Resource.UploaderUsername)
	_, err = f.s.GetTgResource(ctx, 11, share.ResourceID)
	require.Error(t, err)
	f.cfg.AutoCollect = true
	upload := f.privateMessage(7, 700, "")
	upload.Message.From.FirstName = "新昵称"
	upload.Message.Document = &fileMedia{ID: "doc", Name: "清单.zip", Size: 1}
	f.intake(upload)
	var search request.TgFileSearch
	search.Page, search.PageSize = 1, 10
	rows, total, err := f.s.GetTgResourceList(ctx, 10, search)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, rows, 2)
	for i, row := range rows {
		require.Equal(t, "700", row.UploaderID)
		require.Equal(t, "新昵称", row.UploaderName)
		require.Empty(t, row.UploaderUsername)
		require.NoError(t, f.s.DeleteTgResource(ctx, 10, row.ID))
		require.NoError(t, db.Model(&model.TgFileUploader{}).Where("owner_id = ? AND bot_record_id = ?", 10, f.bot.ID).Count(&count).Error)
		require.EqualValues(t, 1-i, count)
	}
}

func TestBackfillFileUploaders(t *testing.T) {
	f := newFileFixture(t)
	db := f.s.db
	for index, sources := range [][]string{{"700", "700"}, {"700", "701"}, {"-123"}, {"700", "-123"}, {"700"}, {}, {"-123"}} {
		r := model.TgResource{OwnerID: 10, BotRecordID: f.bot.ID, WarehouseID: f.warehouse.ID, Status: "ready"}
		require.NoError(t, db.Omit("UploaderID").Create(&r).Error)
		for n, source := range sources {
			item := model.TgResourceItem{OwnerID: 10, BotRecordID: f.bot.ID, ResourceID: r.ID, SourceChatID: source, SourceMessageID: int64(10*index + n + 1), Kind: "text"}
			require.NoError(t, db.Create(&item).Error)
		}
		if index == 6 {
			d := model.TgFileDraft{ResourceID: r.ID, OwnerID: 10, BotRecordID: f.bot.ID, UserID: "702", SourceChatID: "-123"}
			require.NoError(t, db.Create(&d).Error)
		}
	}
	var before, after []model.TgResource
	require.NoError(t, db.Order("id").Find(&before).Error)
	require.NoError(t, BackfillFileUploaders(db))
	require.NoError(t, BackfillFileUploaders(db))
	require.NoError(t, db.Order("id").Find(&after).Error)
	for i, expected := range []string{"700", "", "", "", "700", "", "702"} {
		require.Equal(t, expected, after[i].UploaderID)
		require.Equal(t, before[i].UpdatedAt, after[i].UpdatedAt)
	}
	var count int64
	require.NoError(t, db.Model(&model.TgFileUploader{}).Count(&count).Error)
	require.EqualValues(t, 2, count)
}

func TestFileUploaderAvatarSync(t *testing.T) {
	f := newFileFixture(t)
	share := f.makeSet(1)
	db, ctx := f.s.db, t.Context()
	var pic bytes.Buffer
	require.NoError(t, jpeg.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 320, 320)), nil))
	photos := `{"ok":true,"result":{"photos":[[{"file_id":"photo-file","file_unique_id":"private-key","width":320,"height":320}]]}}`
	downloads, lookups := 0, 0
	f.s.client.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		switch path.Base(r.URL.Path) {
		case "getChat":
			lookups++
			data, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"chat_id":700}`, string(data))
			return testTelegramReply(200, `{"ok":true,"result":{"id":700,"type":"private","first_name":"小雨","username":"xiao_yu"}}`)
		case "getUserProfilePhotos":
			data, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"user_id":700,"limit":1}`, string(data))
			return testTelegramReply(200, photos)
		case "getFile":
			return testTelegramReply(200, `{"ok":true,"result":{"file_path":"photos/uploader.jpg"}}`)
		case "uploader.jpg":
			downloads++
			return testTelegramReply(200, pic.String())
		default:
			t.Fatal("unexpected method")
			return nil, nil
		}
	})
	refresh := func() model.TgFileUploader {
		var current, updated model.TgFileUploader
		require.NoError(t, db.First(&current).Error)
		f.s.syncFileUploader(ctx, mockToken, current)
		require.NoError(t, db.First(&updated).Error)
		require.NotNil(t, updated.NextSyncAt)
		return updated
	}
	profile := refresh()
	require.Equal(t, "小雨", profile.Name)
	require.Equal(t, "xiao_yu", profile.Username)
	require.True(t, profile.NextSyncAt.After(time.Now().Add(23*time.Hour)))
	size, err := jpeg.DecodeConfig(bytes.NewReader(profile.Avatar))
	require.NoError(t, err)
	require.Equal(t, avatarSize, size.Width)
	info, err := f.s.GetTgResource(ctx, 10, share.ResourceID)
	require.NoError(t, err)
	require.Equal(t, profile.Avatar, info.Resource.UploaderAvatar)
	body, err := json.Marshal(info)
	require.NoError(t, err)
	for _, secret := range []string{mockToken, "private-key", "photo-file", "photos/uploader.jpg", "sourceChatId", "ownerId"} {
		require.NotContains(t, string(body), secret)
	}
	require.Equal(t, profile.Avatar, refresh().Avatar)
	require.Equal(t, 1, downloads)
	require.Equal(t, 1, lookups)
	photos = `{"ok":false,"error_code":500}`
	failed := refresh()
	require.Equal(t, profile.Avatar, failed.Avatar)
	require.True(t, failed.NextSyncAt.Before(time.Now().Add(6*time.Minute)))
	photos = `{"ok":true,"result":{"photos":[]}}`
	require.Empty(t, refresh().Avatar)
}
