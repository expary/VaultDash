package service

import (
	"context"
	"net/http"
	"time"
)

type fileMenuCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// 私聊和群聊可以分别覆盖默认菜单，三个范围都要更新。上传命令只在管理员帮助中展示。
func (s *TgBotService) syncFileCommands(ctx context.Context, token string) string {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	private := []fileMenuCommand{{"start", "领取文件"}, {"help", "查看文件使用说明"}, {"id", "查看我的 Telegram ID"}}
	group := []fileMenuCommand{{"help", "查看文件使用说明"}}
	for _, menu := range []struct {
		scope    string
		commands []fileMenuCommand
	}{{"default", private}, {"all_private_chats", private}, {"all_group_chats", group}} {
		ok, code := telegramCall[bool](ctx, s.client, token, "setMyCommands", map[string]any{
			"scope": map[string]string{"type": menu.scope}, "commands": menu.commands,
		})
		if code != http.StatusOK || !ok {
			return "error"
		}
	}
	ok, code := telegramCall[bool](ctx, s.client, token, "setChatMenuButton", map[string]any{
		"menu_button": map[string]string{"type": "commands"},
	})
	if code != http.StatusOK || !ok {
		return "error"
	}
	return "synced"
}

const fileHelp = "<b>文件收录</b>\n\n/new 标题　创建合集\n/title 新标题　修改标题\n/preview　查看目录\n/done　保存并分享，匹配自动发布订阅\n新建合集可点击「选择分类」，或用「仅入库」跳过发布。\n/cancel　取消收录\n/list　查看最近合集\n/append 分享ID　向已有合集追加文件\n分享 ID 是分享链接中 start= 后以 R_ 开头的完整内容。"

const fileRecipientHelp = "<b>文件领取</b>\n\n打开分享链接，点击「开始」即可领取文件。没有链接时，请向分享者索取。"

// 领取链接已由 handleFileDelivery 处理。私聊帮助不依赖仓库和上传权限。
func privateFileGuide(m *fileMessage, command, user string, admin bool) string {
	switch command {
	case "/id":
		return "你的 Telegram ID 为 <code>" + user + "</code>。"
	case "/start", "/help":
		if admin {
			return fileRecipientHelp + "\n\n" + fileHelp + "\n\n私聊新建合集后，可点「主帖图片」选择前几张做主图，点「发布目标」选择频道或群组。\n/caption 文案　设置这次发布的主帖文案"
		}
		return fileRecipientHelp
	}
	if admin {
		return ""
	}
	switch command {
	case "/new", "/append", "/title", "/caption", "/preview", "/done", "/cancel", "/list":
		return "你没有上传管理权限。请使用分享链接领取文件。"
	case "":
		if m.Text != "" {
			return fileRecipientHelp
		}
		if m.item().Kind != "" {
			return "你没有上传权限，文件未保存。请使用分享链接领取文件。"
		}
		return ""
	default:
		return "此命令不可用，请发送 /help 查看文件使用说明。"
	}
}
