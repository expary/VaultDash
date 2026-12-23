package request

import "time"

// TgUploadReq 的 files 是导入目录中的相对路径。远程上传改用 items 提交文件清单。
type TgUploadReq struct {
	MainPhotoCount int               `json:"mainPhotoCount,omitempty" binding:"min=0,max=10"`
	Caption        string            `json:"caption,omitempty" binding:"max=1024"`
	TargetIDs      []uint            `json:"targetIds,omitempty" binding:"omitempty,min=1,max=100,dive,gt=0"`
	ScheduledAt    *time.Time        `json:"scheduledAt,omitempty"`
	Categories     []string          `json:"categories,omitempty" binding:"max=100,dive,required,max=32"`
	AutoPublish    bool              `json:"autoPublish,omitempty"`
	WarehouseID    uint              `json:"warehouseId" binding:"required"`
	RequestID      string            `json:"requestId" binding:"omitempty,max=80"`
	Title          string            `json:"title" binding:"max=128"`
	AutoShare      *bool             `json:"autoShare"`
	Files          []string          `json:"files" binding:"max=1000,dive,required,max=512"`
	Items          []TgUploadFileReq `json:"items" binding:"max=1000,dive"`
}
type TgUploadFileReq struct {
	FileName string `json:"fileName" binding:"required,max=255"`
	FileSize int64  `json:"fileSize" binding:"gt=0"`
	SHA256   string `json:"sha256" binding:"required,len=64,hexadecimal"`
}
type TgUploadChunkReq struct {
	ID       uint  `form:"id" binding:"required"`
	Position int   `form:"position" binding:"min=1"`
	Offset   int64 `form:"offset" binding:"min=0"`
}
type TgUploadAction struct {
	ID      uint `json:"id" form:"id" binding:"required"`
	Confirm bool `json:"confirm"`
}
type TgUploadKeyReq struct {
	WarehouseID uint     `json:"warehouseId" binding:"required"`
	Name        string   `json:"name" binding:"required,max=64"`
	Digest      string   `json:"digest" binding:"required,len=64,hexadecimal"`
	AllowedIPs  []string `json:"allowedIps" binding:"required,min=1,max=50,dive,required,max=64"`
}

type TgImportMessageReq struct {
	MessageID    int64  `json:"messageId" binding:"required,gt=0"`
	MediaGroupID string `json:"mediaGroupId,omitempty" binding:"omitempty,max=80"`
}

type TgImportMessagesReq struct {
	WarehouseID    uint                 `json:"warehouseId" binding:"required"`
	RequestID      string               `json:"requestId" binding:"required,max=80"`
	ConfirmForward uint                 `json:"confirmForward,omitempty"` // 仅在人工核对转发回执不明的消息后填写本次提示的编号
	Title          string               `json:"title" binding:"required,max=128"`
	Description    string               `json:"description,omitempty" binding:"max=1000"`
	AutoShare      *bool                `json:"autoShare"`
	Categories     []string             `json:"categories,omitempty" binding:"max=100,dive,required,max=32"`
	AutoPublish    bool                 `json:"autoPublish,omitempty"`
	TargetIDs      []uint               `json:"targetIds,omitempty" binding:"omitempty,min=1,max=100,dive,gt=0"`
	MainPhotoCount int                  `json:"mainPhotoCount,omitempty" binding:"min=0,max=10"`
	Caption        string               `json:"caption,omitempty" binding:"max=1024"`
	ScheduledAt    *time.Time           `json:"scheduledAt,omitempty"`
	Messages       []TgImportMessageReq `json:"messages" binding:"required,min=1,max=1000,dive"`
}
