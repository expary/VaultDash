package response

import "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"

type TgBotGroupResult struct {
	Groups      []model.TgBotGroup `json:"groups"`
	Verified    int                `json:"verified"`
	Left        int                `json:"left"`
	Unconfirmed int                `json:"unconfirmed"`
	Discovery   string             `json:"discovery,omitempty"`
}
