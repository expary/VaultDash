# Telegram 文件仓库与分享

## 从私密群生成一个分享链接

1. 在 Telegram 创建私密群组，将专用 Bot 设为群管理员。在 VaultDash 的「Telegram → Bot 管理」添加该 Bot 并检测，确认已同步用户名。在「详情 → 群聊与频道」核验该群。
2. 在「文件仓库」选择 Bot 和私密群，绑定并启用仓库。文件仓库只支持普通群和超级群。请限制仓库成员范围，群内成员能看到原文件和在群内生成的链接。
3. 在「Bot 管理 → 文件设置」选择默认仓库，输入允许上传的 Telegram 用户数字 ID。确认该 Bot 没有交给其他服务接收消息，再开启「接收文件与领取请求」。新分享默认使用「全部发送」。
4. 管理员在仓库群或 Bot 私聊中发送 `/new 摄影课程`，依次上传多批文件、相册和说明文字。等 Telegram 发完全部消息后，发送 `/preview` 核对，再发送 `/done`。Bot 会给出资源编号和一个可复制的链接。整个合集没有预设文件数量上限，20 个和 103 个文件均为测试示例。实际吞吐量受 Telegram 限流、数据库和服务器资源影响。
5. 领取者打开 `https://t.me/<Bot用户名>?start=R_<随机码>`，按 Telegram 客户端提示点「开始」。Bot 在私聊收到带参数的 `/start` 后按顺序发放。领取者无需加入仓库。配置了成员要求时，领取者需先加入管理员指定的另一个群组或频道。

若勾选「自动收录」，手动收录会话之外的单个文件会生成独立链接。同一相册按来源会话和 `media_group_id` 归为一组，收录空闲约两秒后结算。跨相册或需要精确控制起止范围时，先用 `/new` 再上传，最后只发一次 `/done`。自动收录不会单独抓取普通聊天文字。

| 管理员命令 | 作用 |
| --- | --- |
| `/help` | 查看收录命令 |
| `/new 标题` | 开始新合集，标题可省略 |
| `/title 新标题` | 修改新建合集标题 |
| `/preview` | 预览前 30 条，完整目录在后台查看 |
| `/done` | 保存新合集并生成分享，或确认追加 |
| `/cancel` | 丢弃本次收录索引，保留群内原件和原合集 |
| `/list` | 显示当前仓库最近 10 个已保存的合集及编号 |
| `/append 编号` | 追加到已有合集，发送 `/done` 后合并，沿用原分享规则和链接 |

## 存储与发放

- Telegram 保存文件原件。群内上传使用原消息，管理员私聊上传时由 Bot 复制到默认仓库，私聊追加使用目标合集的仓库。VaultDash 数据库保存目录、原消息定位、同一 Bot 可复用的文件引用、文件名、类型、大小、相册关系、文字、说明及格式实体。请单独备份重要原件、数据库和 Bot 加密密钥。
- 支持文档、图片、视频、音频、语音、动画、视频留言和格式化文字。格式以 Telegram 实际收到的消息为准，保留原文件名和无压缩内容时应按文件上传。Bot 生成的消息使用简洁标题、摘要和原生按钮，不添加表情。受保护消息、匿名身份、其他 Bot 及未授权用户不会被收录。
- 单条优先复制仓库消息，原消息不可复制时可按文件引用或已保存的文字实体重发。原相册中连续的内容按顺序重建，每批最多 10 项，不合并独立相册。链接只含随机码，后台详情隐藏内部消息定位、文件引用和 Bot 密文。
- `all` 自动发完整套。`page` 每页最多 10 条，保留相册边界，用户在 24 小时内继续领取。`catalog` 每页展示 8 项，选择一项发一项。次数上限按完整发放任务计，分页续领复用同一任务，目录选取每次单独计。默认有效期和领取上限为 0 时不限制。内容保护使用 Telegram 的 `protect_content`，无法防止外部录制。
- 在「资源管理」可修改标题和描述、调整顺序、移除部分条目、复制追加命令或暂停发放。在「分享管理」可为同一合集创建多条独立规则的链接，支持暂停、到期、限次、成员校验、内容保护、重置和删除。重置会更换随机码，保留领取历史。已发出的 Telegram 消息无法通过暂停或删除分享收回。
- 「领取记录」统计 Telegram 确认的发放进度，不能证明用户已下载。任务按领取时的目录顺序保存，每批重新检查链接、所属 Bot、仓库、资源、有效期和成员资格。限流按 `retry_after` 延后，服务重启后从已确认的进度恢复。若请求结果无法确认，Bot 提示用户先核对，再按需重试本批。此时重试仍可能重复收到部分文件。

## 接收器与权限

- 每个 Bot 默认关闭接收。开启前核验 Webhook、更新订阅、默认仓库和管理员。不会删除已有 Webhook 或改写更新订阅。发生轮询冲突时停止该 Bot 的接收器。更换 Token 后需要重新核验并启用。消息接收开启期间，群组同步复用已有接收器，避免再次轮询。接收器会确认该 Bot 的更新，请使用专用 Bot。
- 上传权限以 Telegram 用户 ID 白名单为准。收录会话按 Bot、来源聊天、管理员和相册隔离。仓库绑定、重新启用、私聊转存、群内发布时核验私密性和管理权限。确认仓库公开、Bot 离开或失去管理员身份时停用仓库，恢复权限后需重新启用。Webhook 及临时异常可从「文件设置」查看。
- 仅在数据库中有启用配置时启动对应 Bot 的轮询。活跃 Telegram Bot ID 唯一，数据库租约避免多个实例同时接收。同一 Bot 的更新按 `update_id` 推进，忽略启用前积压的普通消息。上传以 Bot、来源聊天和消息 ID 去重。每分钟同一领取者最多新建 20 个任务，单个任务中的文件数不受此频率限制。
- 插件启动时迁移 `telegram_file_configs`、`telegram_warehouses`、`telegram_resources`、`telegram_resource_items`、`telegram_file_drafts`、`telegram_shares` 和 `telegram_deliveries`。角色 `888` 获得新建菜单与接口的初始授权。其他角色需授予相应菜单及 API。登录身份由 JWT 与 Casbin 校验，业务数据按登录账号隔离。
- 删除合集只清理本地索引与关联分享，保留历史领取记录和群消息。先处理未完成的追加，再删除合集。只有空仓库可解绑，启用中的默认仓库应先切换或关闭接收。移除 Bot 前需解绑所有仓库，移除时会清理其本地配置和领取记录。

## 前后端契约

前端请求入口为 `web/src/plugin/tgbot/api/tg-file.js`，服务端统一使用 `/tgBot/` 前缀，沿用 [Bot 管理](telegram-bots.md) 的身份校验及响应结构。响应主键为 `ID`，请求主键为 `id`，`botRecordId` 为本地 Bot 数字主键，Telegram 用户和聊天 ID 使用十进制字符串。所有时间以 RFC 3339 传递。

| 方法 | 操作 | 参数与结果 |
| --- | --- | --- |
| GET | `getTgFileConfig` | 按 `botRecordId` 读取配置、运行状态、最近活动与错误 |
| PUT | `updateTgFileConfig` | 保存 `botRecordId`、`enabled`、`adminIds`、`defaultWarehouseId`、`autoCollect`、`mode`、`protect`、`expireHours`、`maxClaims` 和 `requiredChatId` |
| GET | `getTgWarehouseList` | 返回仓库、已缓存的群资料和文件、合集、体积统计 |
| POST / PUT | `createTgWarehouse` / `updateTgWarehouse` | 提交 `botRecordId`、`chatId`、`name`、`enabled`，更新另传 `id`，群与 Bot 绑定不可更换 |
| POST / DELETE | `verifyTgWarehouse` / `deleteTgWarehouse` | 核验使用 JSON 正文 `id`，解绑使用查询参数 `id` |
| GET | `getTgResourceList` / `getTgResource` | 列表支持 `warehouseId`、`resourceId`、`kind`。详情按 `id` 返回 `resource`、`items`、`shares` |
| PUT | `updateTgResource` | 提交 `id`、`title`、`description`、`status` 和 `updatedAt`。重排时传完整有序 `itemIds`，遗漏的项目会从索引移除。版本冲突需先刷新 |
| DELETE | `deleteTgResource` | 查询参数 `id` |
| GET | `getTgShareList` / `getTgDeliveryList` | 可按 `resourceId` 筛选，分别返回分享链接和领取进度 |
| POST / PUT | `createTgShare` / `updateTgShare` | 提交 `resourceId`、`mode`、`enabled`、`protect`、`requiredChatId`、`maxClaims`、可空的 `expiresAt`。更新另传 `id` |
| POST / DELETE | `resetTgShare` / `deleteTgShare` | 重置使用 JSON 正文 `id`，删除使用查询参数 `id` |

四个列表共用 `page`、`pageSize`、`keyword`、`botRecordId`、`status`、`startCreatedAt` 和 `endCreatedAt`。默认每页 10 条，最多 100 条，返回 `{ page, pageSize, total, list }`。状态枚举及详细字段见 Swagger。接口与消息测试使用独立 SQLite 和模拟 Telegram API，不需要真实 Token。
