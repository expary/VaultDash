package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
)

var errPublishMedia = errors.New("无法读取所选媒体，请核对文件类型、大小和本地 Bot API 媒体目录")

type publishAttachment struct {
	field, name string
	file        *os.File
	size        int64
}
type publishMessage struct {
	method string
	params map[string]any
	files  []publishAttachment
	count  int
}

func (m *publishMessage) close() {
	for _, f := range m.files {
		f.file.Close()
	}
}

func (s *TgBotService) publishFile(ctx context.Context, token string, item model.TgResourceItem, field, kind string) (publishAttachment, error) {
	var a publishAttachment
	limit := publishFileLimit(kind)
	if item.FileSize > limit {
		return a, errPublishMedia
	}
	client := *s.client
	client.Timeout = 30 * time.Minute
	remote, code, retry := fileCall[telegramFile](ctx, &client, token, "getFile", map[string]string{"file_id": item.FileID})
	if code == http.StatusTooManyRequests {
		return a, telegramRateLimit(retry)
	}
	if code != http.StatusOK || int64(remote.Size) > limit {
		return a, errPublishMedia
	}
	file := openTelegramFile(token, remote.Path)
	if file == nil {
		return a, errPublishMedia
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit || item.FileSize > 0 && info.Size() != item.FileSize {
		file.Close()
		return a, errPublishMedia
	}
	name := "video.mp4"
	if kind == "photo" {
		name = "preview.jpg"
		if strings.EqualFold(filepath.Ext(item.FileName), ".png") || item.MimeType == "image/png" {
			name = "preview.png"
		}
	}
	return publishAttachment{field: field, name: name, file: file, size: info.Size()}, nil
}

func (s *TgBotService) preparePublishMessage(ctx context.Context, token string, t model.TgPublishTask, items []model.TgResourceItem) (*publishMessage, error) {
	if len(items) < 1 || len(items) > 10 {
		return nil, errPublishMedia
	}
	m := &publishMessage{params: map[string]any{"chat_id": t.ChatID, "protect_content": t.Protect}, count: len(items)}
	if t.PostID != 0 {
		if t.ReplyID <= 0 {
			return nil, errPublishChanged
		}
		if t.DiscussionID != "" {
			m.params["chat_id"] = t.DiscussionID
		}
		// 禁止 Telegram 在原帖被删除后降级成普通群消息。
		m.params["reply_parameters"] = map[string]any{"message_id": t.ReplyID, "allow_sending_without_reply": false}
	}
	media := make([]map[string]any, 0, len(items))
	for i, item := range items {
		kind := "photo"
		if t.PostID != 0 {
			switch {
			case slices.Contains(t.VideoIDs, item.ID):
				kind = "video"
			case !slices.Contains(t.ReplyPhotoIDs, item.ID):
				m.close()
				return nil, errPublishChanged
			}
		}
		if publishKind(item) != kind {
			m.close()
			return nil, errPublishMedia
		}
		ref := item.FileID
		if item.Kind == "document" {
			field := kind
			if len(items) > 1 {
				field = fmt.Sprintf("image%d", i)
				ref = "attach://" + field
			} else {
				ref = ""
			}
			a, err := s.publishFile(ctx, token, item, field, kind)
			if err != nil {
				m.close()
				return nil, err
			}
			m.files = append(m.files, a)
		}
		part := map[string]any{"type": kind, "media": ref}
		media = append(media, part)
	}
	if len(items) > 1 {
		m.method = "sendMediaGroup"
		m.params["media"] = media
	} else {
		kind := publishKind(items[0])
		if kind == "photo" {
			m.method = "sendPhoto"
		} else {
			m.method = "sendVideo"
		}
		if len(m.files) == 0 {
			m.params[kind] = items[0].FileID
		}
	}
	if t.PostID == 0 {
		first := m.params
		if len(media) > 1 {
			first = media[0]
		}
		first["caption"] = t.Caption
		// Telegram 实体按 UTF-16 计数。仅标记末尾引导语里的关键词，保留用户文案原样。
		if t.Mode == "comment" && t.CommentKeyword != "" {
			if i := strings.LastIndex(t.Caption, "「"+t.CommentKeyword+"」"); i >= 0 {
				first["caption_entities"] = []map[string]any{{"type": "code", "offset": len(utf16.Encode([]rune(t.Caption[:i] + "「"))), "length": len(utf16.Encode([]rune(t.CommentKeyword)))}}
			}
		}
	}
	return m, nil
}

// 文档需以新媒体类型重新上传。只在内存拼接 multipart 边界，视频直接从已打开的文件流式读取。
func (m *publishMessage) multipart(ctx context.Context, token string) (*http.Request, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for k, v := range m.params {
		value, ok := v.(string)
		if !ok {
			data, err := json.Marshal(v)
			if err != nil {
				return nil, errPublishMedia
			}
			value = string(data)
		}
		if writer.WriteField(k, value) != nil {
			return nil, errPublishMedia
		}
	}
	var parts []io.Reader
	var length int64
	for _, a := range m.files {
		if _, err := writer.CreateFormFile(a.field, a.name); err != nil {
			return nil, errPublishMedia
		}
		length += int64(buf.Len()) + a.size
		parts = append(parts, bytes.NewReader(bytes.Clone(buf.Bytes())), io.LimitReader(a.file, a.size))
		buf.Reset()
	}
	if writer.Close() != nil {
		return nil, errPublishMedia
	}
	parts = append(parts, bytes.NewReader(buf.Bytes()))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, localBotEndpoint+"/bot"+token+"/"+m.method, io.MultiReader(parts...))
	if err != nil {
		return nil, errPublishMedia
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.ContentLength = length + int64(buf.Len())
	return req, nil
}

type publishReceipt struct {
	ID   int64 `json:"message_id"`
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
}

func (m *publishMessage) send(ctx context.Context, client *http.Client, token string) (int64, int, int) {
	var result json.RawMessage
	var code, retry int
	c := *client
	c.Timeout = 2 * time.Minute
	if len(m.files) == 0 {
		result, code, retry = fileCall[json.RawMessage](ctx, &c, token, m.method, m.params)
	} else {
		req, err := m.multipart(ctx, token)
		if err != nil {
			return 0, 400, 0
		}
		c.Timeout = 2 * time.Hour
		result, code, retry = telegramResponse[json.RawMessage](&c, req, m.method)
	}
	if code != http.StatusOK {
		return 0, code, retry
	}
	var receipts []publishReceipt
	if m.count > 1 {
		if json.Unmarshal(result, &receipts) != nil {
			return 0, 0, 0
		}
	} else {
		receipts = make([]publishReceipt, 1)
		if json.Unmarshal(result, &receipts[0]) != nil {
			return 0, 0, 0
		}
	}
	if !validMessageReceipts(receipts, m.count, fmt.Sprint(m.params["chat_id"])) {
		return 0, 0, 0
	}
	return receipts[0].ID, code, retry
}

func validMessageReceipts(receipts []publishReceipt, count int, chat string) bool {
	if count < 1 || len(receipts) != count {
		return false
	}
	seen := make(map[int64]bool, len(receipts))
	for _, r := range receipts {
		if r.ID <= 0 || seen[r.ID] || fmt.Sprint(r.Chat.ID) != chat {
			return false
		}
		seen[r.ID] = true
	}
	return true
}
