package service

import "encoding/json"

// Keep only rights relevant to groups or channels. Absent flags remain unknown.
var adminRights = []string{
	"can_manage_chat", "can_delete_messages", "can_manage_video_chats", "can_restrict_members",
	"can_promote_members", "can_change_info", "can_invite_users", "can_pin_messages", "can_manage_topics",
	"can_manage_tags", "can_post_stories", "can_edit_stories", "can_delete_stories", "can_send_welcome_messages",
}
var channelAdminRights = []string{
	"can_manage_chat", "can_post_messages", "can_edit_messages", "can_delete_messages", "can_manage_direct_messages",
	"can_manage_video_chats", "can_restrict_members", "can_promote_members", "can_change_info", "can_invite_users",
	"can_post_stories", "can_edit_stories", "can_delete_stories", "can_send_welcome_messages",
}
var memberRights = []string{
	"can_send_messages", "can_send_audios", "can_send_documents", "can_send_photos", "can_send_videos",
	"can_send_video_notes", "can_send_voice_notes", "can_send_polls", "can_send_other_messages",
	"can_add_web_page_previews", "can_react_to_messages", "can_edit_tag", "can_change_info", "can_invite_users",
	"can_pin_messages", "can_manage_topics",
}

func groupPermissions(chat groupChat, role string, raw json.RawMessage) map[string]bool {
	keys := adminRights
	if chat.Type == "channel" {
		if role != "administrator" && role != "creator" {
			return nil
		}
		keys = channelAdminRights
	}
	switch role {
	case "member":
		// getChatMember has no individual flags for an unrestricted member.
		raw = chat.Permissions
		keys = memberRights
	case "restricted":
		keys = memberRights
	}
	var fields map[string]json.RawMessage
	if role != "creator" && json.Unmarshal(raw, &fields) != nil {
		return nil
	}
	permissions := make(map[string]bool, len(keys))
	for _, key := range keys {
		if key == "can_manage_topics" && chat.Type != "supergroup" {
			continue
		}
		if role == "creator" {
			permissions[key] = true
			continue
		}
		switch string(fields[key]) {
		case "true":
			permissions[key] = true
		case "false":
			permissions[key] = false
		}
	}
	return permissions
}
