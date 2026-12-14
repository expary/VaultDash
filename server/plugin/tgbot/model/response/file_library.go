package response

import "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"

type TgWarehouseInfo struct {
	model.TgWarehouse
	PendingApplications int64             `json:"pendingApplications"`
	ReceiverStatus      string            `json:"receiverStatus" gorm:"-"`
	Group               *model.TgBotGroup `json:"group" gorm:"-"`
	ResourceCount       int               `json:"resourceCount"`
	FileCount           int               `json:"fileCount"`
	TotalSize           int64             `json:"totalSize"`
}

type TgUploadInviteCode struct {
	Code string `json:"code"`
}

type TgUploadReview struct {
	AdminIDs []string `json:"adminIds"`
	Notified bool     `json:"notified"`
}

type TgResourceInfo struct {
	model.TgResource
	Kinds            []string `json:"kinds" gorm:"-"`
	UploaderName     string   `json:"uploaderName"`
	UploaderUsername string   `json:"uploaderUsername"`
	UploaderAvatar   []byte   `json:"uploaderAvatar" swaggertype:"string" format:"byte"`
	WarehouseName    string   `json:"warehouseName"`
	Claims           int64    `json:"claims"`
}

type TgShareInfo struct {
	model.TgShare
	ResourceTitle string `json:"resourceTitle"`
	URL           string `json:"url" gorm:"-"`
	Username      string `json:"-"`
}

type TgShareListItem struct {
	TgShareInfo
	RequiredGroup  *model.TgChatProfile `json:"requiredGroup" gorm:"-"`
	Kinds          []string             `json:"kinds" gorm:"-"`
	RecipientCount int64                `json:"recipientCount"`
}

type TgDeliveryInfo struct {
	model.TgDelivery
	ResourceTitle string `json:"resourceTitle"`
	ShareCode     string `json:"shareCode"`
}

type TgResourceDetail struct {
	Resource TgResourceInfo         `json:"resource"`
	Items    []model.TgResourceItem `json:"items"`
	Shares   []TgShareInfo          `json:"shares"`
}
