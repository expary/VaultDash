package api

import (
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/request"
	_ "github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/model/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/tgbot/service"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/netip"
	"os"
	"path"
)

// uploadSourceIP 默认只认直连地址。显式启用本机代理时，仅回环来源可使用
// X-VaultDash-Upload-IP；反向代理必须覆盖该头，不能透传客户端提供的值。
func uploadSourceIP(r *http.Request) (netip.Addr, bool) {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}, false
	}
	ip := peer.Addr().Unmap()
	if os.Getenv("VAULTDASH_TG_UPLOAD_TRUST_LOOPBACK_PROXY") == "1" && ip.IsLoopback() {
		if forwarded := r.Header.Values("X-VaultDash-Upload-IP"); len(forwarded) > 0 {
			if len(forwarded) != 1 {
				return netip.Addr{}, false
			}
			parsed, err := netip.ParseAddr(forwarded[0])
			if err != nil || parsed.Zone() != "" {
				return netip.Addr{}, false
			}
			ip = parsed.Unmap()
		}
	}
	return ip, ip.IsValid() && ip.Zone() == ""
}

// UploadAuth 挂载于独立上传入口，密钥仅可操作自身创建的任务。
func (a *TgBotApi) UploadAuth(c *gin.Context) {
	ip, valid := uploadSourceIP(c.Request)
	if !valid {
		c.Abort()
		response.FailWithMessage("无效的调用地址", c)
		return
	}
	key, ok := tgBotService.AuthorizeUpload(c.Request.Context(), c.GetHeader("X-Upload-Key"), ip)
	defer func() {
		tgBotService.RecordUploadCall(key, ip.String(), path.Base(c.FullPath()), c.GetBool("tgUploadOK"))
	}()
	if !ok {
		c.Abort()
		response.FailWithMessage("接口密钥或来源 IP 未获授权", c)
		return
	}
	c.Set("tgUploadActor", service.UploadActor{OwnerID: key.OwnerID, KeyID: key.ID, WarehouseID: key.WarehouseID})
	c.Next()
}
func uploadActor(c *gin.Context) service.UploadActor {
	if v, ok := c.Get("tgUploadActor"); ok {
		return v.(service.UploadActor)
	}
	return service.UploadActor{OwnerID: utils.GetUserID(c)}
}

// CreateTgUploadTask 创建原文件批量上传任务
// @Tags TgBot
// @Summary 创建原文件批量上传任务
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgUploadReq true "创建原文件批量上传任务"
// @Success 200 {object} response.Response{data=response.TgUploadInfo}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/createTgUploadTask [post]
func (a *TgBotApi) CreateTgUploadTask(c *gin.Context) {
	var in request.TgUploadReq
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	data, err := tgBotService.CreateTgUploadTask(c.Request.Context(), uploadActor(c), in)
	uploadResponse(c, data, err)
}

// ImportTgMessages registers messages another account or Bot already sent to the warehouse.
// @Tags TgBot
// @Summary 直接入库已发送的 Telegram 消息
// @Description 在同一私密仓库临时转发媒体并清理副本。转发回执不明时，核对仓库后用原清单加上错误提示中的 confirmForward 编号重试。
// @Security ApiKeyAuth
// @Accept application/json
// @Produce application/json
// @Param data body request.TgImportMessagesReq true "仓库消息编号和入库选项"
// @Success 200 {object} response.Response{data=response.TgImportInfo}
// @Failure 401 {object} response.Response "接口密钥或来源 IP 未获授权"
// @Router /tgBot/importTgMessages [post]
func (a *TgBotApi) ImportTgMessages(c *gin.Context) {
	var in request.TgImportMessagesReq
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	data, err := tgBotService.ImportTgMessages(c.Request.Context(), uploadActor(c), in)
	uploadResponse(c, data, err)
}

// UploadTgFileChunk 按文件序号和字节偏移接收二进制分片
// @Tags TgBot
// @Summary 按文件序号和字节偏移接收二进制分片
// @Security ApiKeyAuth
// @Produce application/json
// @Accept octet-stream
// @Param id query int true "任务 ID"
// @Param position query int true "文件序号，从 1 开始"
// @Param offset query int true "字节偏移，从 0 开始"
// @Param data body string true "原始分片，最多 16 MB"
// @Success 200 {object} response.Response{data=int}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/uploadTgFileChunk [post]
func (a *TgBotApi) UploadTgFileChunk(c *gin.Context) {
	var in request.TgUploadChunkReq
	if c.ShouldBindQuery(&in) != nil || c.ContentType() != "application/octet-stream" || c.Request.ContentLength > service.MaxUploadChunk {
		response.FailWithMessage("请检查分片参数、类型和大小", c)
		return
	}
	offset, err := tgBotService.UploadTgFileChunk(c.Request.Context(), uploadActor(c), in, c.Request.Body)
	uploadResponse(c, offset, err)
}

// CompleteTgUploadTask 完成传输并排队入库
// @Tags TgBot
// @Summary 完成传输并排队入库
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgUploadAction true "完成传输并排队入库"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/completeTgUploadTask [post]
func (a *TgBotApi) CompleteTgUploadTask(c *gin.Context) {
	var in request.TgUploadAction
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	uploadResponse(c, nil, tgBotService.ChangeTgUploadTask(c.Request.Context(), uploadActor(c), in, "complete"))
}

// RetryTgUploadTask 重试上传任务，回执不明时需确认
// @Tags TgBot
// @Summary 重试上传任务，回执不明时需确认
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgUploadAction true "重试上传任务，回执不明时需确认"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/retryTgUploadTask [post]
func (a *TgBotApi) RetryTgUploadTask(c *gin.Context) {
	var in request.TgUploadAction
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	uploadResponse(c, nil, tgBotService.ChangeTgUploadTask(c.Request.Context(), uploadActor(c), in, "retry"))
}

// CancelTgUploadTask 取消上传并删除任务临时文件
// @Tags TgBot
// @Summary 取消上传并删除任务临时文件
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgUploadAction true "取消上传并删除任务临时文件"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/cancelTgUploadTask [post]
func (a *TgBotApi) CancelTgUploadTask(c *gin.Context) {
	var in request.TgUploadAction
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	uploadResponse(c, nil, tgBotService.ChangeTgUploadTask(c.Request.Context(), uploadActor(c), in, "cancel"))
}

// GetTgUploadTask 查询上传任务及文件进度
// @Tags TgBot
// @Summary 查询上传任务及文件进度
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "记录 ID" minimum(1)
// @Success 200 {object} response.Response{data=response.TgUploadInfo}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgUploadTask [get]
func (a *TgBotApi) GetTgUploadTask(c *gin.Context) {
	var in request.TgUploadAction
	if c.ShouldBindQuery(&in) != nil {
		response.FailWithMessage("请检查记录编号", c)
		return
	}
	data, err := tgBotService.GetTgUploadTask(c.Request.Context(), uploadActor(c), in.ID)
	uploadResponse(c, data, err)
}

// GetTgUploadTaskList 分页查询上传任务
// @Tags TgBot
// @Summary 分页查询上传任务
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" default(1)
// @Param pageSize query int false "每页条数" default(10) maximum(100)
// @Param keyword query string false "关键词"
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "开始时间"
// @Param endCreatedAt query string false "结束时间"
// @Param status query string false "状态"
// @Param warehouseId query int false "仓库编号"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response.TgUploadInfo}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgUploadTaskList [get]
func (a *TgBotApi) GetTgUploadTaskList(c *gin.Context) {

	listFiles(c, tgBotService.GetTgUploadTaskList)
}

// GetTgUploadKeyList 分页查询上传接口及授权范围，默认仅可用密钥
// @Tags TgBot
// @Summary 分页查询上传接口及授权范围，默认仅可用密钥
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" default(1)
// @Param pageSize query int false "每页条数" default(10) maximum(100)
// @Param keyword query string false "关键词"
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "开始时间"
// @Param endCreatedAt query string false "结束时间"
// @Param status query string false "默认仅可用密钥，传 revoked 查看已撤销密钥"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]response.TgUploadKeyInfo}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgUploadKeyList [get]
func (a *TgBotApi) GetTgUploadKeyList(c *gin.Context) {

	listFiles(c, tgBotService.GetTgUploadKeyList)
}

// GetTgUploadCallList 分页查询上传接口调用记录
// @Tags TgBot
// @Summary 分页查询上传接口调用记录
// @Security ApiKeyAuth
// @Produce application/json
// @Param page query int false "页码" default(1)
// @Param pageSize query int false "每页条数" default(10) maximum(100)
// @Param keyword query string false "关键词"
// @Param botRecordId query int false "Bot 本地记录 ID"
// @Param startCreatedAt query string false "开始时间"
// @Param endCreatedAt query string false "结束时间"
// @Param keyId query int false "接口编号"
// @Success 200 {object} response.Response{data=response.PageResult{list=[]model.TgUploadCall}}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgUploadCallList [get]
func (a *TgBotApi) GetTgUploadCallList(c *gin.Context) {

	listFiles(c, tgBotService.GetTgUploadCallList)
}

// CreateTgUploadKey 登记仓库上传密钥摘要及 IP 白名单
// @Tags TgBot
// @Summary 登记仓库上传密钥摘要及 IP 白名单
// @Security ApiKeyAuth
// @Produce application/json
// @Accept application/json
// @Param data body request.TgUploadKeyReq true "登记仓库上传密钥摘要及 IP 白名单"
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/createTgUploadKey [post]
func (a *TgBotApi) CreateTgUploadKey(c *gin.Context) {
	var in request.TgUploadKeyReq
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	if c.ShouldBindJSON(&in) != nil {
		response.FailWithMessage("请检查请求参数", c)
		return
	}
	finish(c, tgBotService.CreateTgUploadKey(c.Request.Context(), utils.GetUserID(c), in))
}

// RevokeTgUploadKey 撤销上传密钥
// @Tags TgBot
// @Summary 撤销上传密钥
// @Security ApiKeyAuth
// @Produce application/json
// @Param id query int true "记录 ID" minimum(1)
// @Success 200 {object} response.Response
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/revokeTgUploadKey [delete]
func (a *TgBotApi) RevokeTgUploadKey(c *gin.Context) {
	var in request.TgUploadAction
	if c.ShouldBindQuery(&in) != nil {
		response.FailWithMessage("请检查记录编号", c)
		return
	}
	finish(c, tgBotService.RevokeTgUploadKey(c.Request.Context(), utils.GetUserID(c), in.ID))
}

// GetTgBotEndpoint 检查本地 Telegram Bot API 服务
// @Tags TgBot
// @Summary 检查本地 Telegram Bot API 服务
// @Security ApiKeyAuth
// @Produce application/json
// @Success 200 {object} response.Response{data=response.TgBotEndpoint}
// @Failure 401 {object} response.Response "未登录或登录已过期"
// @Router /tgBot/getTgBotEndpoint [get]
func (a *TgBotApi) GetTgBotEndpoint(c *gin.Context) {
	response.OkWithData(tgBotService.GetTgBotEndpoint(c.Request.Context()), c)
}

func uploadResponse(c *gin.Context, data any, err error) {
	c.Set("tgUploadOK", err == nil)
	groupResponse(c, data, err)
}
