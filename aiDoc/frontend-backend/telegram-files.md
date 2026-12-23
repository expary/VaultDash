# Telegram 文件仓库与分享

## 页面与授权

「Telegram」下有「Bot 管理」「TG 文件管理」和[「TG 发布管理」](telegram-publishing.md)三个二级页面。进入「TG 文件管理」后，按顺序展示已授权的「文件仓库」「资源管理」「分享管理」「领取记录」「接口管理」。默认打开文件仓库，未获该项授权时打开首个可用标签。旧页面链接会跳转到对应标签。

五个标签与 Bot 管理共用[管理列表](../examples/frontend/management-list.md)。名称最多显示前 10 个可见字符，点击名称或「详情」查看完整资料。状态和统计分列，编辑、复制、暂停与删除统一收在「操作」。资源页的「筛选」提供仓库、文件类型和日期。仓库页待审数量可直接打开申请列表，接口页的「开发文档」打开批量上传指南。

「资源详情」默认打开「内容目录」，按列对齐类型、大小、相册和操作。点文件名查看全文与说明，右上角问号提供排序与追加说明。「分享链接」管理当前合集的链接，「合集资料」展示归属和上传者，并提供名称与描述编辑。切换页签保留待保存的变更，草稿只读。

「文件管理设置」分为「接收设置」「上传权限」「分享规则」。点仓库待审数量直接进入「上传权限」。审批、移除管理员和刷新加入码仍按各自确认流程立即生效。默认仓库、接收和新分享规则通过底部按钮保存。

分享名称前保留编号，便于区分同一合集的多个链接。`recipientCount` 仅统计当前分享码下至少成功领取一次的不同 Telegram 用户。重复领取计一人，仅失败、部分成功和未完成的不计入。重置链接后新码人数从零开始，原有 `claims` 和 `maxClaims` 仍用于累计领取次数和限额。领取记录按用户与分享码显示最新进度，失败原因、完整时间与分享标识在详情中。

资源与分享列表共用 `kinds` 数组。单类型显示一个彩色标签，多种类型显示「混合」，详情显示全部类型。脚本以文档发送的媒体优先按 MIME 判断，缺少媒体 MIME 时按常见扩展名识别。筛选和标签使用同一规则。目录中的 `items[].kind` 仍保留 Telegram 的原始发送类型。

新页面路由为 `TelegramFiles`，路径为 `/layout/telegram/files`。在角色管理中勾选「TG 文件管理」，通过「分配按钮」选择标签权限 `warehouses`、`resources`、`shares`、`deliveries`、`interfaces`，再授予对应的 API 权限。升级时按旧菜单逐项迁移角色授权，原来指向旧页面的默认首页改为「TG 文件管理」。后续启动保留管理员的授权调整。旧的 `uploads` 标签及对应按钮授权在升级时清理，旧书签优先打开「接口管理」，无此权限则进入已授权的首个标签。后台上传接口与队列保留。

## 群组与频道资料

仓库绑定、默认仓库、资源筛选与详情、接口授权使用同一 Bot 下的群组头像。仓库保留自定义名称，群组改名后可按新群名搜索仓库。`getTgUploadKeyList` 用 `group` 返回授权仓库的群组资料。`getTgShareList` 用 `requiredGroup` 返回领取前需加入的群组或频道。两者都只包含聊天 ID、名称、类型、头像和头像状态，查不到时返回 null。

分享规则仍可手填聊天 ID。填写后通过 `getTgBotGroupList` 匹配该 Bot 已核验的群组或频道，匹配到时显示头像和名称。未匹配到的 ID 仍按原有规则校验。同步不会改写仓库名、分享条件或目标 ID。

## 从私密群生成一个分享链接

1. 在 Telegram 创建私密群组，将专用 Bot 设为群管理员。在 VaultDash 的「Telegram → Bot 管理」添加该 Bot 并检测，确认已同步用户名。在「详情 → 群聊与频道」核验该群。
2. 在「TG 文件管理 → 文件仓库」选择未占用的 Bot 和私密群，绑定并启用仓库。文件仓库只支持普通群和超级群。请限制仓库成员范围，群内成员能看到原文件和在群内生成的链接。
3. 在仓库列表点击「操作 → 接收设置」，或从「Bot 管理 → 操作 → 文件设置」进入。选择默认仓库，确认没有其他程序在接收该 Bot 的消息，再打开「接收文件与领取请求」并保存。仓库状态和 Bot 接收状态分开显示。上传管理员可暂时留空，此时无人能通过 Telegram 聊天收录文件，但仍可通过链接领取。需要上传时，用户私聊 Bot 手动发送 `/apply`，管理者在「上传权限 → 上传申请」中核对身份，点击「允许」或「拒绝」。自动化脚本可使用该 Bot 的「免审加入码」直接加入，见下文。
4. 管理员在仓库群或 Bot 私聊中发送 `/new 摄影课程`，依次上传多批文件、相册和说明文字。等 Telegram 发完全部消息后，发送 `/preview` 核对，再发送 `/done`。Bot 会给出分享 ID 和一个可复制的链接。整个合集没有预设文件数量上限，20 个和 103 个文件均为测试示例。实际吞吐量受 Telegram 限流、数据库和服务器资源影响。
5. 领取者打开 `https://t.me/<Bot用户名>?start=R_<随机码>`，按 Telegram 客户端提示点「开始」。Bot 在私聊收到带参数的 `/start` 后按顺序发放。领取者无需加入仓库。配置了成员要求时，领取者需先加入管理员指定的另一个群组或频道。

如需按分类分发，可以新建合集后点击「选择分类」勾选多项，或用 `/new 摄影课程 #摄影` 指定标签。手选或清空会覆盖标签。点击「仅入库」可保存分享和分类并跳过本次分发。发送 `/done` 或点击「保存合集」时，只会自动提交匹配且已开启自动发布的订阅。其余目标可在[「TG 发布管理」](telegram-publishing.md)中预览和确认。追加和普通自动收录均不会触发自动发布。

若勾选「自动收录」，手动收录会话之外的单个文件会生成独立链接。同一相册按来源会话和 `media_group_id` 归为一组，收录空闲约两秒后结算。跨相册或需要精确控制起止范围时，先用 `/new` 再上传，最后只发一次 `/done`。自动收录不会单独抓取普通聊天文字。

| 管理员命令 | 作用 |
| --- | --- |
| `/help` | 查看收录命令 |
| `/new 标题` | 开始新合集，标题可省略 |
| `/title 新标题` | 修改新建合集标题 |
| `/preview` | 预览前 30 条，完整目录在后台查看 |
| `/done` | 保存新合集并生成分享，或确认追加 |
| `/cancel` | 丢弃本次收录索引，保留群内原件和原合集 |
| `/list` | 显示当前仓库最近 10 个已保存的合集，管理员私聊中附上可复制的追加命令 |
| `/append 分享ID` | 使用链接中 `start=` 后的完整分享码，保留 `R_` 和大小写。上传文件后发送 `/done` 合并 |

### 追加到已有合集

- 仅当前 Bot 的上传管理员能追加。Bot 按账号、Bot、已启用的仓库和分享 ID 定位合集，群内操作还要匹配来源仓库。普通领取者持有分享 ID 也无法追加。旧命令 `/append 1` 会提示新格式。
- 「资源管理 → 操作」「资源管理 → 详情」及私聊 `/list` 默认选取该合集最新创建的分享。也可以在「分享管理 → 操作」复制指定链接的追加命令。没有分享时先创建一条。
- 追加会更新整个合集。后续领取使用最新目录，所有分享保留各自的领取规则和计数。暂停、过期或次数用尽只影响领取，管理员仍可整理内容。重置或删除链接会使旧分享 ID 失效。若在追加期间发生，`/done` 会拒绝合并，请使用 `/cancel` 取消草稿，再复制当前的追加命令。

### 合集上传者

- 资源列表显示创建合集的 Telegram 用户头像。悬停头像或打开详情可查看姓名、用户名与用户 ID。群内和私聊都取实际发送收录命令或首条自动收录消息的人，转发来源和后续追加者不会替换创建人。
- 旧数据优先采用草稿发送者。已保存的合集仅在所有留存内容都来自同一私聊时补回上传者，来源不明确时显示「未知」。
- 接收器启用时，后台按账号、Bot 和用户缓存头像缩略图，通常每 24 小时刷新一次。暂时失败时保留缓存，确认没有可见头像时显示用户图标。删除最后一个相关合集后清理缓存。

## 存储与发放

- Telegram 保存文件原件。群内上传使用原消息，管理员私聊上传时由 Bot 复制到默认仓库，私聊追加使用目标合集的仓库。VaultDash 数据库保存目录、原消息定位、同一 Bot 可复用的文件引用、文件名、类型、大小、相册关系、文字、说明及格式实体。请单独备份重要原件、数据库和 Bot 加密密钥。
- 支持文档、图片、视频、音频、语音、动画、视频留言和格式化文字。格式以 Telegram 实际收到的消息为准，保留原文件名和无压缩内容时应按文件上传。Bot 生成的消息使用简洁标题、摘要和原生按钮，不添加表情。受保护消息、匿名身份、其他 Bot 及未授权用户不会被收录。
- 单条优先复制仓库消息，原消息不可复制时可按文件引用或已保存的文字实体重发。原相册中连续的内容按顺序重建，每批最多 10 项，不合并独立相册。链接只含随机码，后台详情隐藏内部消息定位、文件引用和 Bot 密文。
- `all` 自动发完整套。`page` 每页最多 10 条，保留相册边界，用户在 24 小时内继续领取。`catalog` 每页展示 8 项，选择一项发一项。次数上限按完整发放任务计，分页续领复用同一任务，目录选取每次单独计。默认有效期和领取上限为 0 时不限制。内容保护使用 Telegram 的 `protect_content`，无法防止外部录制。
- 在「资源管理」可修改标题和描述、调整顺序、移除部分条目、复制追加命令或暂停发放。在「分享管理」可为同一合集创建多条独立规则的链接，支持暂停、到期、限次、成员校验、内容保护、重置和删除。重置会更换随机码，保留领取历史。已发出的 Telegram 消息无法通过暂停或删除分享收回。
- 「领取记录」按账号、Bot、分享记录、分享码和 Telegram 用户分组，只展示每组最新一次领取。按创建时间倒序，时间相同取较大编号，去重后再筛选、计数和分页。重置前后的分享码分开显示，原始任务、领取次数和续领进度不变。进度统计 Telegram 确认的发送数量，不能证明用户已下载。任务按领取时的目录顺序保存，每批重新检查链接、所属 Bot、仓库、资源、有效期和成员资格。限流按 `retry_after` 延后，服务重启后从已确认的进度恢复。若请求结果无法确认，Bot 提示用户先核对，再按需重试本批。此时重试仍可能重复收到部分文件。
- 同一 Bot 对同一用户的连续发放跨分享累计。正常批次间隔至少 1 秒，累计确认 10 条后在相册边界休息至少 4 秒，再按原速继续。10 秒未发送就清除该用户的累计值。不同用户独立调度，分页仍须用户点击续领。4 秒内连续发起领取时减少重复进度提示。

## 接收器与权限

- 每个 Bot 只能新绑定一个仓库。打开绑定窗口时刷新 Bot 列表，已占用项不可选。后端在群核验前和写入事务中检查占用。停用仓库保留占用，解绑后释放。仓库列表与 Bot 详情共用群头像组件，使用 `group.avatar` 的 JPEG 缩略图，重新核验可刷新头像。
- 每个 Bot 默认关闭接收。开启前核验 Webhook、更新订阅、默认仓库和已填写的管理员 ID。不会删除已有 Webhook 或改写更新订阅。发生轮询冲突时停止该 Bot 的接收器。更换 Token 后需要重新核验并启用。消息接收开启期间，群组同步复用已有接收器，避免再次轮询。接收器会确认该 Bot 的更新，请使用专用 Bot。
- 在「接收设置」点击「更新机器人键盘」，按钮高亮并显示「保存后更新」。再次点击取消本次选择。确认保存后，按钮旁显示「更新中」，完成后显示「已更新」。重新打开时保留上次结果，普通保存不会重复提交更新。接收器首次成功轮询后会替换默认、全部私聊和全部群聊的通用命令，并将默认菜单按钮改为命令列表。指定语言或单个聊天的专属菜单保留。同步失败时接收器继续运行，可以再次选择「更新机器人键盘」并保存重试。服务重启不会重复覆盖已同步的菜单。
- 启用前的普通消息会跳过。启动后请在私聊重新发送 `/start` 或 `/help` 获取领取说明，授权管理员还会看到收录命令。私聊未授权上传和旧命令会收到提示，旧自定义键盘会随普通文本回复移除。带分享码的 `/start` 继续走领取流程。
- [频道评论私发](telegram-publishing.md#评论私发)复用现有接收器。每条匹配的评论分别私发可复制的专属链接，评论区的临时提示约 5 秒后删除。私聊 `/start` 会优先补发本人未过期、等待启动的入口。`/start C_…` 及其目录、续领按钮均核对评论人、Bot 和帖子，绑定原分享并沿用领取限制。领取记录使用原分享码统计，私信与按钮仅携带个人入口。普通 `/start R_…` 仍可正常使用。
- `/apply` 是隐藏命令，菜单、帮助和拒绝上传的提示均不展示。只受理当前 Bot 私聊中的个人申请，使用实际发送人的数字 ID。单发 `/apply` 进入待审列表。已有上传权限、首次申请和重复申请均不回复。同一账号、Bot 和发送人最多一条待审记录。
- 「接收设置」的待审列表每 15 秒刷新一次，也可手动刷新。审批立即生效，不必保存设置。拒绝后静默移除，用户可以再次申请。允许后把申请人加入当前 Bot 的上传管理员名单，私聊只发一次「通过」。通知失败时后台提示，授权仍生效。下一条消息按新名单处理，旧文件不会补录。管理员上限为 100 人，达到上限时保留待审记录。后台接口直接添加时清理该用户的待审记录，不发审批通知。
- 在管理员区域点击「编辑」，用标签上的 × 立即移除对应用户，只撤销该用户在当前 Bot 的上传权限。待审行和管理员标签均优先使用该账号、Bot 和用户的 Telegram 缓存缩略图，无图片时显示默认图标。接收器异步同步头像。移除后如不再需要用户资料则清理缓存，已有资源的上传者资料保留。
- 每个 Bot 独立生成六位数字加入码，保留前导零。管理员在「免审加入码」点击「复制命令」，将完整的 `/apply 六位码` 交给可信的脚本，由需要授权的 Telegram 用户账号私聊对应 Bot。命中后立即加入管理员名单，清理本人的待审申请，只在新授权时回复「通过」。错误码、多余参数、群聊和已授权用户静默忽略，不转入审批。成功后可以直接发文件或收录命令。脚本重试时，已授权账号不会再收到成功消息。
- 加入码首次读取时生成，可重复使用。关闭页面、刷新待审列表、保存设置、重启和移除管理员均不换码。只有确认刷新加入码才使旧码失效，已加入的管理员不受影响。移除持有码的管理员时还应手动换码并同步更新脚本。不要公开包含加入码的截图或记录命令正文。每个 Bot 的十分钟计数窗口内，同一用户输错 5 次或所有用户合计输错 30 次后，暂停对应范围的带码加入，直到窗口结束或手动换码。普通申请和收录不受影响。
- 聊天上传权限以 Telegram 用户 ID 白名单为准。收录会话按 Bot、来源聊天、管理员和相册隔离。仓库绑定、重新启用、私聊转存、群内发布时核验私密性和管理权限。确认仓库公开、Bot 离开或失去管理员身份时停用仓库，恢复权限后需重新启用。Webhook 及临时异常可从「文件设置」查看。
- 仅在数据库中有启用配置时启动对应 Bot 的轮询。活跃 Telegram Bot ID 唯一，数据库租约避免多个实例同时接收。同一 Bot 的更新按 `update_id` 推进，忽略启用前积压的普通消息。上传以 Bot、来源聊天和消息 ID 去重。每分钟同一领取者最多新建 20 个任务，单个任务中的文件数不受此频率限制。
- 插件启动时迁移 `telegram_file_configs`、`telegram_upload_applications`、`telegram_upload_invites`、`telegram_warehouses`、`telegram_resources`、`telegram_resource_items`、`telegram_file_drafts`、`telegram_shares` 和 `telegram_deliveries`。角色 `888` 获得新建菜单与接口的初始授权。其他角色需授予相应菜单及 API。登录身份由 JWT 与 Casbin 校验，业务数据按登录账号隔离。
- 删除合集只清理本地索引与关联分享，保留历史领取记录和群消息。先处理未完成的追加，再删除合集。只有空仓库可解绑，启用中的默认仓库应先切换或关闭接收。移除 Bot 前需解绑所有仓库，移除时会清理其本地配置和领取记录。

## 前后端契约

前端请求入口为 `web/src/plugin/tgbot/api/tg-file.js`，服务端统一使用 `/tgBot/` 前缀，沿用 [Bot 管理](telegram-bots.md) 的身份校验及响应结构。响应主键为 `ID`，请求主键为 `id`，`botRecordId` 为本地 Bot 数字主键，Telegram 用户和聊天 ID 使用十进制字符串。所有时间以 RFC 3339 传递。

| 方法 | 操作 | 参数与结果 |
| --- | --- | --- |
| GET | `getTgFileConfig` | 按 `botRecordId` 读取配置、运行状态、最近活动与错误。`adminProfiles` 按 `userId` 匹配管理员，含 `name`、`username`、`avatar`（Base64 JPEG 或空值）。`commandStatus` 为空、`pending`、`synced` 或 `error` |
| PUT | `updateTgFileConfig` | 保存 `botRecordId`、`enabled`、`adminIds`、`defaultWarehouseId`、`autoCollect`、`mode`、`protect`、`expireHours`、`maxClaims` 和 `requiredChatId`。省略 `adminIds` 保留当前名单，传空数组清空。管理界面保存普通设置时不传名单。旧版接口可附带 `previousAdminIds`，与最新名单冲突时拒绝保存。启用时可传 `syncCommands` 请求一次菜单同步 |
| GET | `getTgUploadInvite` | 必填 `botRecordId`，首次生成并返回 `code` 六位数字字符串。仅经单独授权的接口返回，禁止缓存 |
| POST | `resetTgUploadInvite` | JSON 提交 `botRecordId`，手动刷新并返回新的 `code`，旧码立即失效 |
| DELETE | `removeTgUploadAdmin` | 通过查询参数提交 `botRecordId` 和 `userId`，立即移除指定管理员 |
| GET | `getTgUploadApplicationList` | 必填 `botRecordId`，可按 `keyword` 搜索姓名、用户名或用户 ID。分页返回 `ID`、`botRecordId`、`userId`、`name`、`username`、`avatar`（Base64 JPEG 或空值）和 `createdAt` |
| PUT | `reviewTgUploadApplication` | 提交申请 `id`、`botRecordId` 和 `decision`（`allow` 或 `reject`）。返回最新 `adminIds` 和通过通知是否送达 Telegram 的 `notified`。拒绝时 `notified` 为 `false` |
| GET | `getTgWarehouseList` | 返回仓库、所属 Bot 的 `receiverStatus` 和待审数 `pendingApplications`、已缓存的群资料和文件、合集、体积统计，不返回管理员名单 |
| POST / PUT | `createTgWarehouse` / `updateTgWarehouse` | 提交 `botRecordId`、`chatId`、`name`、`enabled`，更新另传 `id`，群与 Bot 绑定不可更换 |
| POST / DELETE | `verifyTgWarehouse` / `deleteTgWarehouse` | 核验使用 JSON 正文 `id`，解绑使用查询参数 `id` |
| GET | `getTgResourceList` / `getTgResource` | 列表支持 `warehouseId`、`resourceId`、`kind`。详情按 `id` 返回 `resource`、`items`、`shares`。列表行及详情中的 `resource` 包含 `kinds`、`uploaderId`（字符串）、`uploaderName`、`uploaderUsername` 和 `uploaderAvatar`（Base64 JPEG 或空值） |
| PUT | `updateTgResource` | 提交 `id`、`title`、`description`、`status` 和 `updatedAt`。重排时传完整有序 `itemIds`，遗漏的项目会从索引移除。版本冲突需先刷新 |
| DELETE | `deleteTgResource` | 查询参数 `id` |
| GET | `getTgShareList` / `getTgDeliveryList` | 可按 `resourceId` 筛选，分别返回分享链接（含 `kinds`、`recipientCount`）和最近领取进度 |
| POST / PUT | `createTgShare` / `updateTgShare` | 提交 `resourceId`、`mode`、`enabled`、`protect`、`requiredChatId`、`maxClaims`、可空的 `expiresAt`。更新另传 `id` |
| POST / DELETE | `resetTgShare` / `deleteTgShare` | 重置使用 JSON 正文 `id`，删除使用查询参数 `id` |

上述四个列表共用 `page`、`pageSize`、`keyword`、`botRecordId`、`status`、`startCreatedAt` 和 `endCreatedAt`。默认每页 10 条，最多 100 条，返回 `{ page, pageSize, total, list }`。状态枚举及详细字段见 Swagger。接口与消息测试使用独立 SQLite 和模拟 Telegram API，不需要真实 Token。

## 本地 Bot API 和接收状态

所有 Bot 共享一个本地服务。接口管理页单次调用 `GET /tgBot/getTgBotEndpoint`，无需 Bot 编号。返回的 `localAddress`、`localReady` 和 `maxFileSize` 分别为固定回环地址、探测结果和单文件字节上限。探测根路径时不发送 Token，服务就绪不代表每个 Bot 都已核验。已移除模式切换接口及其角色授权，列表不再返回 `apiMode`。旧数据库中的模式和切换字段不再参与运行。首次迁移请先阅读[部署与脚本说明](../../deploy/telegram/README.md)。

- 一个 Bot 只能有一个更新接收入口。Webhook 已启用时保留原配置并拒绝启动长轮询。若有明确的非空更新订阅，须同时包含 `message` 和 `callback_query`。启用接收前还会检查 VaultDash 里的重复接收。
- 轮询遇到 HTTP 409 时会再次核验 Webhook 和订阅，停止该 Bot 的接收并记录原因。界面不会显示 Webhook URL。数据库保存失败和探测失败分别提示。
- 使用原有 Webhook 的 Bot 可以仅上传入库。必须显式传 `autoShare: false`，上传过程不改订阅、不拉取更新、不生成链接。省略该参数或设为 `true` 时，要求已同步用户名并开启文件接收。绑定仓库、私密性和管理员权限始终需要核验。

## 上传与多 Bot 队列

「接口管理」以紧凑列表展示可用的仓库密钥和历史调用。撤销后从密钥列表和筛选项中移除，保留调用记录。开发文档通过弹窗提供账号私聊、批量脚本和 HTTP 三种用法，详见[批量上传开发文档](../../deploy/telegram/BATCH_UPLOAD.md)。

- [个人账号示例](../../deploy/telegram/account_upload.py) 由已登录的个人客户端调用，按目标 Bot 分流。私聊新建草稿使用默认仓库，检查同一条进度消息的更新，文件数符合预期才保存。
- [仓库脚本](../../deploy/telegram/upload_queue.py) 支持 `--wait` 等待、`--status 仓库编号 任务编号` 单独查询和 `--show-link` 显式输出链接。使用原密钥及相同清单可以续传。

管理端通过 `web/src/plugin/tgbot/api/tg-upload.js` 调用密钥、调用记录和服务状态接口。独立监听器只开放下表前六项，路径前缀同为 `/tgBot/`，按直连来源 IP 与 `X-Upload-Key` 鉴权。每个密钥只能操作自己在授权仓库中创建的任务。网页使用 JWT 和 Casbin，无需上传密钥。

| 方法 | 操作 | 参数与结果 |
| --- | --- | --- |
| POST | `createTgUploadTask` | `warehouseId` 指向已绑定 Bot 的仓库。可传 `requestId`、`title`、`autoShare`。远程传 `items` 数组，每项含 `fileName`、`fileSize`、`sha256`。同机导入可改传 `files` 相对路径数组。返回任务和文件进度 |
| POST | `uploadTgFileChunk` | 查询参数 `id`、`position`（从 1 开始）、`offset`（从 0 开始），正文为至多 16 MiB 的 `application/octet-stream`。返回该文件已确认的字节数 |
| POST | `completeTgUploadTask` | JSON 正文 `id`，所有文件已传完才可排队。导入任务创建后直接排队 |
| GET | `getTgUploadTask` | 查询参数 `id`，返回 `status`、`files[].received`、`sentFiles`、`resourceId`、`shareUrl` 等 |
| POST | `retryTgUploadTask` | JSON 正文 `id`。回执不明时需先核对仓库并传 `confirm: true` |
| POST | `cancelTgUploadTask` | JSON 正文 `id`，清理本地暂存分片。发送中和已成功的任务不能取消 |
| GET | `getTgUploadTaskList` / `getTgUploadKeyList` / `getTgUploadCallList` | 管理端分页查询。任务可按仓库筛选。密钥默认只返回可用项，显式传 `status=revoked` 可查已撤销项。调用记录可按密钥编号筛选 |
| POST / DELETE | `createTgUploadKey` / `revokeTgUploadKey` | 创建传 `warehouseId`、`name`、`digest` 和 `allowedIps`。明文仅在浏览器生成并显示一次。撤销传查询参数 `id` |

- 一个任务对应一个资源，最多 1000 个文件，单文件上限为 2000 × 1024 × 1024 字节。同机导入目录为 `VAULTDASH_TG_IMPORT_DIR/<账号 ID>/<仓库 ID>/`。按账号、密钥和请求编号去重，同一编号重复提交不同清单会被拒绝。
- 脚本按资源选定仓库及对应密钥。服务按 Bot 记录分别选择已排队的任务，同一 Bot 优先处理发送中的任务，再按任务编号取队首。限流会延迟当前 Bot，其他 Bot 继续上传。每个后台进程最多并行处理 4 个 Bot。每次只为同一个 Bot 发送一个文件，任务的目的仓库不会改变。
- 任务按 `receiving → queued → sending → success` 推进，多文件任务在文件之间重新排队。只有收到全部回执才一次性创建资源和可选的默认分享。失败、回执不明和取消分别为 `failed`、`uncertain` 和 `cancelled`。租约过期且有未确认回执时进入人工核对，不自动重发。
