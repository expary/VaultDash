package request

type TgDashboardQuery struct {
	BotRecordID uint `form:"botRecordId" json:"botRecordId"`
}

type TgDashboardSync struct {
	BotRecordID uint   `json:"botRecordId" binding:"required"`
	ChatID      string `json:"chatId" binding:"required,max=20"`
}
