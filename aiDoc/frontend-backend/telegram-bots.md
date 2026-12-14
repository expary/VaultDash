# Telegram Bot 暂存约定

## 入口与权限

前端入口为 `web/src/plugin/tgbot/view/index.vue`，动态路由为 `#/layout/telegram/bots`。后台由 `server/plugin/tgbot/plugin.go` 加载。在初始化时向角色 `888` 授予新建菜单和接口，后续重启保留管理员对已有菜单与接口的授权调整。允许其他角色访问时，需要同时授予父子菜单和下表中的接口权限。

所有接口经过 JWT 和 Casbin 鉴权。记录所有者取自登录用户 ID。本地数字主键在列表响应中为 `ID`，单条操作按框架通用请求使用 `id`。`botId` 是 Token 冒号前的数字字符串。同一用户不能重复添加同一个 `botId`。保存只做本地校验，检测时通过 Telegram 的 getMe 核对身份，该操作不会开启消息接收。接收消息和自动分享需要在「操作 → 文件设置」中单独启用，纯入库可独立使用，详见 [Telegram 文件仓库与分享](telegram-files.md)。

Bot 管理使用[统一管理列表](../examples/frontend/management-list.md)。列表显示头像、短名称、用户名、状态和最近检测时间。点击名称或「详情」查看完整资料、连接状态、仓库占用、别名、备注与群组。群聊与频道按名称折叠，展开可查看完整名称、ID、权限并重新核验。检测、文件设置、编辑与移除在「操作」菜单中。

Bot 资料、群聊与频道和文件管理设置使用[公共抽屉](../examples/frontend/management-list.md#弹窗与右侧抽屉)。资料页复用 `RecordFields` 展示简介与本地信息。添加、编辑和移除 Bot 沿用同一主题与操作栏顺序。

## 接口升级范围

2026-12-13 起，Bot 的 9 个接口统一采用框架的操作名，具体方法及路径见下表。原短路径停用，升级后已打开的页面需刷新。主表沿用 `telegram_bots`，基础字段使用 `global.GVA_MODEL`。移除操作改为 DELETE 查询参数。初始化时在同一事务内迁移 API 记录和原有角色授权，保留已撤销的权限。群聊与频道沿用 `telegram_bot_groups` 的联合主键。

## 请求和响应

前端统一通过 `web/src/plugin/tgbot/api/tg-bot.js` 调用，部署时由反向代理处理 `/api` 前缀。响应统一为 `{ code, data, msg }`，`code` 为 `0` 表示成功。

| 方法 | 路径 | 参数与行为 |
| --- | --- | --- |
| GET | `/tgBot/getTgBotPublicKey` | `data` 为 Base64 编码的 32 字节服务器公钥。 |
| GET | `/tgBot/getTgBotList` | `page` 默认 1，`pageSize` 默认 10，最大 100。`keyword` 最多 64 个字符，可搜索 Telegram 名称、用户名（可带 @）、本地别名、Bot ID 和备注。 |
| POST | `/tgBot/checkTgBot` | JSON 请求体只传本地记录 `id`。返回检测状态、时间与已缓存的 Telegram 资料。 |
| GET | `/tgBot/getTgBotGroupList` | 查询参数 `id`。只读取本机保存的已核验群聊和频道，按最近核验时间倒序返回。 |
| POST | `/tgBot/verifyTgBotGroup` | 传 `id` 与 `chat`。`chat` 为负数群聊或频道 ID 字符串或公开的 `@用户名`。 |
| POST | `/tgBot/syncTgBotGroups` | 传 `id`。进入「群聊与频道」或点击「同步列表」时，检查新邀请并核验已保存的群聊和频道。 |
| POST | `/tgBot/createTgBot` | 传入 `sealedToken`。`name` 最多 64 个字符，留空使用 `Bot <botId>`。`note` 最多 300 个字符。 |
| PUT | `/tgBot/updateTgBot` | 传入 `id`、`name` 和 `note`。省略 `sealedToken` 或传空串会保留原 Token。替换时 Bot ID 必须与原记录相同。 |
| DELETE | `/tgBot/deleteTgBot` | 查询参数传 `id`。如有文件仓库需先解绑。移除时清理本地记录、密文、文件配置和领取记录，保留 Telegram 原件。 |

列表的 `data` 为 `{ page, pageSize, total, list }`，按最后更新时间和主键降序排列。各项包含 `ID`、`botId`、`name`、`note`、`CreatedAt`、`UpdatedAt`、`occupied` 和下方检测接口返回的字段。写入操作以成功状态为准，随后重新查询列表。

`occupied` 为布尔值，按当前账号下的文件仓库绑定关系查询。已绑定时列表显示黄色「已占用」，详情仍按 `status` 显示 Token 有效性。仓库停用、停止接收或重新检测均保留占用，解除最后一条绑定后恢复选择。查询筛选和原仓库管理仍可使用该 Bot。

## 开发与验证

- 各层使用 `RouterGroupApp`、`ApiGroupApp` 和 `ServiceGroupApp` 组合入口。以列表查询为例，前端函数名和路由末段均为 `getTgBotList`，Go 接口与服务方法均为 `GetTgBotList`。`TgBotSearch` 嵌入通用 `PageInfo`，API 层负责组装 `response.PageResult`。
- 编辑表单在 `web/src/plugin/tgbot/form/bot-editor.vue`。加密逻辑在 `utils/seal-token.js`。请求层只接收可提交字段，禁止转发整个表单或记录请求正文。
- 在 `server` 目录执行 `go test -race ./plugin/tgbot/...` 验证路径、HTTP 方法、授权迁移、返回字段及数据隔离。更新 Swagger 时，使用 `swag init --propertyStrategy pascalcase` 在临时目录生成文档并仅合入本插件条目，保持 `GVA_MODEL` 中未标注 JSON 名称的时间字段与运行时一致。

## Telegram 资料与头像

- 检测接口返回 `status`、`checkedAt`、`telegramName`、`username`、`profileSyncedAt`、`avatar` 与 `avatarStatus`。时间使用 RFC 3339，缺失时为 null。`username` 不含 @，前端添加前缀并生成 Telegram 主页链接。`name` 保留本地别名，更新 Telegram 资料不覆盖别名和备注。
- 服务端通过 `getMe` 获取姓名和用户名，通过 `getUserProfilePhotos` 读取最新头像。仅在头像变化或缺失时通过 `getFile` 取得绝对路径，在 `VAULTDASH_TG_FILES_DIR` 内对应 Bot 的子目录读取文件并生成最大 160 像素的 JPEG 缩略图。`avatar` 为 Base64 内容或 null。前端只收到图片数据，列表左侧与右侧详情抽屉复用该图片。
- `avatarStatus` 为 `ready` 时使用缩略图，为 `none` 时表示 Telegram 已确认没有头像，为 `unknown` 时保留旧图并提示稍后重试。头像同步失败不影响 Token 可用性。点击头像或「详情」可打开抽屉，通过「同步资料」手动更新。

## 详情中的文字与功能

- `getMyShortDescription` 和 `getMyDescription` 查询默认语言下的简介及描述。`shortDescription`、`description` 值为 null 表示未获取，空字符串表示 Telegram 已确认未设置。单项失败保留上次结果，`descriptionsCurrent` 仅在两项均成功时为真。文字、头像与功能信息不会覆盖别名、备注或决定 Token 是否有效。
- `getMe` 返回的加入群组、内联模式、主 Mini App 及商业账号连接能力分别映射为 `canJoinGroups`、`supportsInlineQueries`、`hasMainWebApp`、`canConnectToBusiness`。`groupPrivacy` 是 `can_read_all_group_messages` 的反值。缺少字段时显示待确认。主 Mini App 仅代表 Bot 主页入口。状态统一由 Vue 和 Element Plus 图标、标签与文字呈现。

## 群聊与频道

「同步列表」和单项核验成功后，发布管理和文件管理会按本地 Bot 编号重新读取有权限访问的数据。当前页面通过事件总线刷新，支持 `BroadcastChannel` 的同源标签页也接收通知。通知只包含本地 Bot 编号，群组、频道的名称和头像从本机群聊记录读取。打开选择器、列表或详情不会触发 Telegram 同步。

- 入口为「Bot 详情 → 群聊与频道」。打开详情先查询本地缓存，进入该标签页或点击「同步列表」时检查新邀请并核验已保存的记录。缓存为空表示暂无已核验记录。前端能在本地将公开地址、群消息链接和频道帖子链接转换为 ID 或公开用户名，私密邀请链接不适用。原始链接和消息编号不发送至服务端。
- `getChat` 接受普通群、超级群和频道。`getChatMember` 核验 Bot 自身身份。群主、频道所有者、管理员、成员和仍然在群内的受限成员可入库。确认离开或被移除后删除对应记录。超时及核验失败时保留原记录和时间。按本地 Bot 主键与聊天 ID 去重，写入前核对登录账号与 Token，移除 Bot 时一并删除本地记录。
- 群聊和频道记录包括 `chatId`、`title`、`type`、`username`、`role`、`verifiedAt`、`permissions` 和 `anonymous`。ID 以字符串传给前端。管理员按聊天类型展示对应管理权限，频道包括发布帖子、编辑帖子和管理私信。普通群成员显示 `getChat.permissions` 的群默认权限，受限成员显示自身权限。仅统计 Telegram 明确返回的布尔权限，匿名管理单独展示。
- `visibility` 根据 Telegram 的公开用户名、活跃用户名或超级群位置判断，值为 `public`、`private` 或 `unknown`。`memberCount` 为成员数或订阅人数，首次获取失败时为 null。`countCurrent` 为假时只显示上次已知值。`avatar` 使用群聊或频道的真实 JPEG 缩略图，`avatarStatus` 为 `ready`、`none` 或 `unknown`。获取失败保留缓存，无可用图片时由 Vue 显示对应类型图标。
- 两种核验接口返回 `groups`、`verified`、`left`、`unconfirmed`，分别表示当前缓存、本次确认加入、确认离开和无法确认的数量。批量核验额外返回 `discovery`。`ready` 表示检查正常，`webhook`、`filtered`、`conflict`、`unavailable`、`backlog` 分别表示已配置 Webhook、未订阅身份变更、与其他服务冲突、暂不可用和待处理更新超过 100 条。
- 进入「群聊与频道」或点击「同步列表」时，优先复核已知聊天和新邀请，再根据 Telegram 返回的 `linked_chat_id` 补查直接关联的频道或讨论组。每个 ID 最多核验一次，双方各自通过 Bot 成员身份核验后才显示。频道由其他用户创建也适用。单项核验仍只检查指定的聊天。此操作不会自动添加发布目标。
- Telegram Bot API 不提供完整历史列表。已开启文件接收的 Bot 通过接收器处理成员身份更新，收到频道新帖或编辑事件时也会补查未记录的频道。每批帖子按频道去重，补查共用 3 秒时限，不收录帖子内容。手动同步不另起轮询。
- 其余 Bot 先查询 `getWebhookInfo`，仅在没有 Webhook 且存在待处理更新时调用一次 `getUpdates`，`timeout=0`、`limit=100`，不传 `offset` 或 `allowed_updates`。从成员身份变更、频道帖子、群消息等事件中提取聊天 ID 并去重核验，不保存消息内容或发送者信息，不确认更新，不修改 Webhook。其他服务的长轮询仍可能受到影响。单次同步整体最多等待 16 秒。

## 可用性检测

- 列表会自动检测新添加、替换 Token 或从旧版本升级后尚未检测的记录。当前页面可见时，每分钟检查上次检测时间，结果已满 5 分钟才自动复查。「操作 → 检测连接」可单独重试，工具栏刷新按钮重新检测当前页。
- `unchecked` 表示待检测，`checkedAt` 为 null。检测中由前端临时展示。`available` 表示 Telegram 确认 Token 且返回了匹配的 Bot ID。`invalid` 表示 Telegram 返回明确的 401 或 404 错误。超时、限流、响应异常及身份不匹配均为 `unknown`。检测结果只反映 Token 可用性，无法判断 Bot 进程是否运行。
- 服务端只访问本机 `http://127.0.0.1:8081` 上的 Telegram Bot API，常规请求超时为 6 秒，整次同步最多等待 10 秒，不跟随重定向。不得记录外部请求地址、网络错误原文或响应原文。检测不更改本地编辑时间。更换 Token 时重置检测状态，旧密文对应的检测结果不能覆盖新状态。

## Token 和持久化

- 浏览器每次提交 Token 都会生成一次性密钥对和随机 nonce，使用 NaCl box 加密。`sealedToken` 是按顺序拼接的 32 字节临时公钥、24 字节 nonce 和带认证信息的密文，整体以标准 Base64 编码。服务器解包校验格式并读取 Bot ID，数据库只保留加密后的 Token。
- 请使用 HTTPS 录入真实 Token。应用层加密无法保证 HTTP 页面和公钥在传输中的真实性。不要在名称、备注、搜索词、日志或文档中写入 Token。名称、Bot ID 和备注按普通文本存储，可用于搜索。
- 可通过 `VAULTDASH_BOT_KEY_FILE` 指定独立私钥文件。默认使用 `STATE_DIRECTORY` 下的 `tgbot.key`，无该变量时使用系统用户配置目录下的 `vaultdash/tgbot.key`。首次空库启动时创建权限为 `0600` 的文件。密钥需妥善保管，单独备份，不入库、不提交到 Git。多实例应使用同一把密钥。
- 有存量记录且密钥文件丢失时，插件会停止注册路由，避免自动生成新密钥。恢复与数据匹配的密钥后重启服务。
