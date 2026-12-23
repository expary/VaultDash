package service

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
)

// 只读取文件收录和领取所需的字段，不保存 Telegram 更新原文。
type fileUpdate struct {
	UpdateID    int64        `json:"update_id"`
	Message     *fileMessage `json:"message"`
	Membership  *chatEvent   `json:"my_chat_member"`
	ChannelPost *chatEvent   `json:"channel_post"`
	EditedPost  *chatEvent   `json:"edited_channel_post"`
	Callback    *struct {
		ID      string       `json:"id"`
		Data    string       `json:"data"`
		From    fileUser     `json:"from"`
		Message *fileMessage `json:"message"`
	} `json:"callback_query"`
}

type fileUser = telegramUser

type fileMedia struct {
	ID        string `json:"file_id"`
	Unique    string `json:"file_unique_id"`
	Name      string `json:"file_name"`
	Size      int64  `json:"file_size"`
	Mime      string `json:"mime_type"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Duration  int    `json:"duration,omitempty"`
	Performer string `json:"performer,omitempty"`
	Title     string `json:"title,omitempty"`
}

type fileMessage struct {
	ThreadID         int64        `json:"message_thread_id"`
	ReplyTo          *fileMessage `json:"reply_to_message"`
	ForwardDate      int64        `json:"forward_date"`
	AutomaticForward bool         `json:"is_automatic_forward"`
	ForwardOrigin    *struct {
		Type      string    `json:"type"`
		Chat      groupChat `json:"chat"`
		MessageID int64     `json:"message_id"`
	} `json:"forward_origin"`
	ID              int64           `json:"message_id"`
	Date            int64           `json:"date"`
	From            fileUser        `json:"from"`
	Chat            groupChat       `json:"chat"`
	SenderChat      *groupChat      `json:"sender_chat"`
	Album           string          `json:"media_group_id"`
	Protected       bool            `json:"has_protected_content"`
	CaptionAbove    bool            `json:"show_caption_above_media"`
	Spoiler         bool            `json:"has_media_spoiler"`
	Text            string          `json:"text"`
	Entities        json.RawMessage `json:"entities"`
	Caption         string          `json:"caption"`
	CaptionEntities json.RawMessage `json:"caption_entities"`
	Photo           []fileMedia     `json:"photo"`
	Video           *fileMedia      `json:"video"`
	Audio           *fileMedia      `json:"audio"`
	Document        *fileMedia      `json:"document"`
	Animation       *fileMedia      `json:"animation"`
	Voice           *fileMedia      `json:"voice"`
	VideoNote       *fileMedia      `json:"video_note"`
}

type mediaOptions struct {
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
	Duration     int    `json:"duration,omitempty"`
	Performer    string `json:"performer,omitempty"`
	Title        string `json:"title,omitempty"`
	Spoiler      bool   `json:"has_spoiler,omitempty"`
	CaptionAbove bool   `json:"show_caption_above_media,omitempty"`
}

func (m *fileMessage) item() model.TgResourceItem {
	var media *fileMedia
	item := model.TgResourceItem{SourceChatID: strconv.FormatInt(m.Chat.ID, 10), SourceMessageID: m.ID, MediaGroupID: m.Album,
		Text: m.Text, Caption: m.Caption, Entities: string(m.Entities), CaptionEntities: string(m.CaptionEntities)}
	switch {
	case len(m.Photo) > 0:
		item.Kind, media = "photo", &m.Photo[len(m.Photo)-1]
	case m.Animation != nil:
		item.Kind, media = "animation", m.Animation
	case m.Video != nil:
		item.Kind, media = "video", m.Video
	case m.Audio != nil:
		item.Kind, media = "audio", m.Audio
	case m.Document != nil:
		item.Kind, media = "document", m.Document
	case m.Voice != nil:
		item.Kind, media = "voice", m.Voice
	case m.VideoNote != nil:
		item.Kind, media = "video_note", m.VideoNote
	case m.Text != "":
		item.Kind = "text"
	}
	if media != nil {
		if media.ID == "" || media.Size < 0 {
			return model.TgResourceItem{}
		}
		item.FileID, item.FileUniqueID, item.FileName, item.FileSize, item.MimeType = media.ID, media.Unique, media.Name, media.Size, media.Mime
		meta, _ := json.Marshal(mediaOptions{Width: media.Width, Height: media.Height, Duration: media.Duration, Performer: media.Performer, Title: media.Title, Spoiler: m.Spoiler, CaptionAbove: m.CaptionAbove})
		item.MediaJSON = string(meta)
	}
	return item
}

func (u fileUpdate) origin() (message *fileMessage, userID, chatID string) {
	message = u.Message
	var from fileUser
	if u.Callback != nil {
		message = u.Callback.Message
		from = u.Callback.From
	} else if message != nil {
		from = message.From
	}
	if message == nil || message.SenderChat != nil || from.ID <= 0 || from.IsBot || message.Chat.ID == 0 || message.ID <= 0 {
		return nil, "", ""
	}
	if message.Chat.Type == "private" && message.Chat.ID != from.ID {
		return nil, "", ""
	}
	return message, strconv.FormatInt(from.ID, 10), strconv.FormatInt(message.Chat.ID, 10)
}

func fileCommand(text, username string) (string, string) {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return "", ""
	}
	cmd, bot, _ := strings.Cut(fields[0], "@")
	if bot != "" && !strings.EqualFold(username, bot) {
		return "/other", ""
	}
	return strings.ToLower(cmd), strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), fields[0]))
}

type fileButton map[string]any
type fileKeys [][]fileButton

func fileAction(label, action string) fileButton {
	return fileButton{"text": label, "callback_data": action}
}

func fileShort(value string, limit int) string {
	v := []rune(strings.TrimSpace(value))
	if len(v) > limit {
		return string(v[:limit-1]) + "…"
	}
	return string(v)
}

func fileBytes(size int64) string {
	value := float64(size)
	for _, unit := range []string{"B", "KB", "MB", "GB", "TB", "PB"} {
		if value < 1024 || unit == "PB" {
			return strconv.FormatFloat(float64(int64(value*100))/100, 'f', -1, 64) + " " + unit
		}
		value /= 1024
	}
	return "0 B"
}

func fileLabel(item model.TgResourceItem) string {
	if item.FileName != "" {
		return fileShort(item.FileName, 60)
	}
	if item.Kind == "text" {
		return fileShort(item.Text, 48)
	}
	if item.Caption != "" {
		return fileShort(item.Caption, 48)
	}
	return map[string]string{"video": "视频", "audio": "音频", "photo": "图片", "voice": "语音", "document": "文档", "animation": "动画", "video_note": "视频留言"}[item.Kind]
}

func fileSummary(r model.TgResource, lead string) string {
	return fmt.Sprintf("<b>%s</b>\n<blockquote>%s %d 个文件，%s</blockquote>", html.EscapeString(r.Title), lead, r.FileCount, fileBytes(r.TotalSize))
}

func (s *TgBotService) fileNotice(ctx context.Context, token, chat string, messageID int64, text string, buttons fileKeys) int64 {
	method := "sendMessage"
	params := map[string]any{"chat_id": chat, "text": text, "parse_mode": "HTML", "link_preview_options": map[string]bool{"is_disabled": true}}
	if messageID != 0 {
		method = "editMessageText"
		params["message_id"] = messageID
	}
	if len(buttons) > 0 {
		params["reply_markup"] = map[string]any{"inline_keyboard": buttons}
	} else if messageID == 0 && validTelegramNumber(chat) {
		// 切换到文件服务后，移除旧程序留在用户私聊底部的自定义键盘。
		params["reply_markup"] = map[string]bool{"remove_keyboard": true}
	}
	result, code := telegramCall[struct {
		ID int64 `json:"message_id"`
	}](ctx, s.client, token, method, params)
	if code == http.StatusOK && result.ID != 0 {
		return result.ID
	}
	return 0
}

func (s *TgBotService) answerFileCallback(ctx context.Context, token, id string) {
	_, _ = telegramCall[bool](ctx, s.client, token, "answerCallbackQuery", map[string]string{"callback_query_id": id})
}
