package request

import (
	"unicode/utf8"

	common "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
)

// TgBotSearch 按当前用户分页查询，keyword 可匹配名称、用户名、ID 或备注。
type TgBotSearch struct {
	common.PageInfo
}

func (q TgBotSearch) Valid() bool {
	return q.Page >= 1 && q.Page <= 1000000 && q.PageSize >= 1 && q.PageSize <= 100 && utf8.RuneCountInString(q.Keyword) <= 64
}

// TgBotInfo 仅接收本地资料和加密后的 Token，更新时可省略密文。
type TgBotInfo struct {
	Name        string `json:"name" form:"name" binding:"max=64"`
	Note        string `json:"note" form:"note" binding:"max=300"`
	SealedToken string `json:"sealedToken" form:"sealedToken" binding:"max=512"`
}

type UpdateTgBotReq struct {
	ID uint `json:"id" form:"id" binding:"required"`
	TgBotInfo
}

type VerifyTgBotGroupReq struct {
	ID   uint   `json:"id" form:"id" binding:"required"`
	Chat string `json:"chat" form:"chat" binding:"required,max=65"`
}
