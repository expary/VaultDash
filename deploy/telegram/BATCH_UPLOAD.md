# 批量上传到 Telegram 文件 Bot

本地 Bot API 运行在 VaultDash 所在的服务器上。你可以从手机或电脑用自己的 Telegram 账号给 Bot 发文件，也可以让程序直接提交文件清单。一个合集交给一个 Bot，需要分流时按合集选择不同 Bot。

| 文件从哪里来 | 使用方式 | 需要的授权 | 去哪里看结果 |
| --- | --- | --- | --- |
| Telegram 个人账号，手工发送或已有账号程序 | 私聊目标 Bot，或调用 [account_upload.py](account_upload.py) | 每个目标 Bot 的上传管理员权限 | 私聊里的「已保存」、分享 ID 和可用链接 |
| 电脑或服务器上的一批文件 | [upload_queue.py](upload_queue.py) + [jobs.json 示例](jobs.example.json) | 对应仓库的接口密钥、允许的来源 IP | 命令行 `--wait` 或 `--status` |
| 已有业务后端 | 直接调用下方六个 HTTP 接口 | 同上 | `getTgUploadTask` |

VaultDash 后台账号用于管理 Bot、仓库和密钥。个人账号的六位加入码只在 Telegram 私聊里使用。脚本接口用仓库密钥，不需要后台登录凭据或 Bot Token。`127.0.0.1:8081` 只供服务器内部的 VaultDash 使用。

## 一、用个人账号给 Bot 发一批文件

### 首次授权

1. 在「Bot 管理」同步用户名，在「文件仓库」为目标 Bot 绑定已启用的私密群。进入「操作 → 接收设置」，选择默认仓库并开启接收。先确认没有别的程序同时接收这个 Bot 的更新。
2. 已经在该 Bot 的「上传管理员」中可以跳过申请。其他账号私聊发送 `/apply`，由管理员在「接收设置 → 上传申请」允许。持有该 Bot 免审加入码的账号也可发送 `/apply ` 后接六位数字，保留前导零。加入码由管理员手动刷新，刷新后旧码失效。
3. 申请命令隐藏。只有新授权成功才回复「通过」。等待审批、被拒绝、错码、重复操作或已有权限时保持静默。用 `/help` 检查是否能看到「文件收录」。不要把加入码放进群聊、代码或日志。

### 先在私聊走通一个合集

| 顺序 | 在同一私聊里操作 | 应看到的结果 |
| --- | --- | --- |
| 1 | 单独发 `/new 课程 A` | Bot 显示「课程 A」和「已收录 0 个文件」 |
| 2 | 依次发送 `01.mp4`、`02.mp4`，等客户端传完 | 进度更新为 2 个文件。Bot 通常编辑原消息 |
| 3 | 发 `/preview` | 核对文件总数和顺序，预览最多列出前 30 项 |
| 4 | 确认无误后发一次 `/done` | 「已保存」、分享 ID，分享可用时显示领取链接 |

课程 B 上传给另一个 Bot，重复这四步即可。每个 Bot 单独授权，私聊新建合集进入该 Bot 的默认仓库。同一账号在同一个私聊同时只保留一个手动草稿。收录中发送的普通文字也会进入合集，文字不计入文件数。若已开启自动收录，草稿之外的单个文件和相册会各自成集，跨多批文件请先发 `/new`。

- 发纯图片时，私聊发送 `/new 海岛日记`，依次上传 5 张图片。点「主帖图片」选 2，发送 `/caption 今天的海边`，点「发布目标」选择频道，再点「完成选择」。`/preview` 可核对图片次序。直接发布或使用「图文混排」模板时，前两张加文案组成一帖，其余三张逐张回复。选 5 张则全部放主帖。可选 1 至 10 张，视频和文字不占张数。
- 未指定目标时，可点「选择分类」或在标题中加 `#分类名`。指定目标后仅处理勾选的频道或群组。点「清空目标」跳过自动分发，点「按分类匹配」恢复按分类路由。`/done` 会为已开启自动发布且满足模板要求的目标排队。点「仅入库」保留编排和分享，跳过本次自动发布。
- 人工发布请打开「TG 发布管理 → 待发布 → 编排与发布 → 直接选目标」，逐图核对「主帖」「回复」「不发」和目标频道，再确认发布。普通文字仍是合集内容，只有 `/caption` 后的文字会替换本次主帖文案。
- 改标题用 `/title 新标题`。追加时用 `/list` 找到目标，发送 `/append R_…`，把 `R_…` 换成分享链接 `start=` 后的完整分享 ID，保留 `R_`。追加完再发 `/done`，指向该合集的链接共用更新后的目录。
- 放弃本次草稿用 `/cancel`，原始群消息仍保留。网络中断先核对 `/preview`、`/list` 和后台资源，避免重复发送已收录文件。

### 接入已经登录的个人账号程序

[account_upload.py](account_upload.py) 面向 Python 3.11+ 和 Telethon 1.x 的已登录个人账号客户端。把它放在现有程序旁边，由现有程序传入已连接的 `client`。示例不读取登录资料，也不会代替你申请权限。只在你控制的客户端中操作，先核对 Bot 用户名和目标仓库。

```python
import asyncio
from account_upload import upload_collection

async def upload_courses(client):
    # 替换成已授权的两个文件 Bot 和本地路径。同一 Bot 的多个合集依次执行。
    batches = {
        "@your_a_bot": [("课程 A", ["a/01.mp4", "a/02.mp4"]), ("课程 C", ["c/01.mp4"])],
        "@your_b_bot": [("课程 B", ["b/01.mp4"])],
    }

    async def send_one_queue(bot, jobs):
        results = []
        for title, paths in jobs:
            result = await upload_collection(client, bot, title, paths, timeout=180)
            # result["shareId"] 和 result["shareUrl"] 可写入自己的业务记录，勿输出到公共日志。
            results.append((title, result))
        return results

    return await asyncio.gather(*(send_one_queue(bot, jobs) for bot, jobs in batches.items()),
                                return_exceptions=True)
```

在已有异步程序中调用 `results = await upload_courses(client)`。每个返回项与一个 Bot 队列对应，失败的队列返回异常对象并停止，其他队列继续。示例以原文件形式逐个上传，间隔一秒。核对收录数后才发 `/done`，同时检查进度消息的编辑和新消息。`timeout` 是每次等待 Bot 回复的秒数。遇到已存在草稿、超时、限流或跳过文件时，先检查该私聊的状态。账号方式没有 HTTP 的 `requestId` 去重，勿自动重放整批。

## 二、用仓库密钥从电脑或服务器批量上传

### 连接和分流

1. 打开「TG 文件管理 → 接口管理 → 创建接口密钥」。仓库 A 绑定 Bot A，仓库 B 绑定 Bot B，分别创建密钥。明文只显示一次，保存到安全位置。撤销后密钥从列表和筛选项中移除，历史调用记录保留。
2. 本机执行指在 VaultDash 服务器上执行。默认地址是 `http://127.0.0.1:9034`，允许来源填 `127.0.0.1`。个人电脑上的 `127.0.0.1` 指向电脑自己。远程调用可在密钥白名单填写调用端的公网出口 IP，使用站点的 /tg-upload/tgBot/ 上传基址。
3. 异机模式下管理员将 `VAULTDASH_TG_UPLOAD_LISTEN` 设成服务器私网地址，如 `10.20.0.5:9034`，重启 VaultDash 并限制防火墙和密钥允许的直连来源 IP。调用时追加 `--host 10.20.0.5 --port 9034`。公网可使用 `--base-url https://你的站点/tg-upload/tgBot/`，自动支持 HTTPS 和路径前缀；当前未配置 HTTPS 时可使用与管理页面相同的 HTTP 地址。8081 和 9034 保持本机监听。

### 准备清单

示例使用 Python 3.11+ 标准库。在 `upload_queue.py` 所在目录运行下列命令。以下用 23 和 45 举例，替换成页面的**仓库编号**，不要填接口编号、Bot 编号或群 ID。只有一个仓库时，删除另一项任务和它的环境变量。用 Bash 依次输入密钥，避免写入命令历史。

```bash
read -rsp '仓库 23 密钥 ' VAULTDASH_UPLOAD_KEY_23
echo
export VAULTDASH_UPLOAD_KEY_23
read -rsp '仓库 45 密钥 ' VAULTDASH_UPLOAD_KEY_45
echo
export VAULTDASH_UPLOAD_KEY_45
```

将 [jobs.example.json](jobs.example.json) 复制为 `jobs.json`，填写真实文件路径。相对路径从运行命令时的工作目录解析。

```json
[
  {"warehouseId": 23, "requestId": "course-a-001", "title": "课程 A", "autoShare": true, "paths": ["a/01.mp4", "a/02.mp4"]},
  {"warehouseId": 45, "requestId": "course-b-001", "title": "课程 B", "autoShare": false, "paths": ["b/01.mp4"]}
]
```

- 每一项对应一个合集，`paths` 按发送顺序填写。每项 1 至 1000 个文件，单文件大于 0 且最多 2000 MiB。`title` 最多 128 个字符，省略时取第一个文件名。
- `autoShare` 在脚本清单中必填。课程 A 入库并按 Bot 默认规则生成分享，需要同步 Bot 用户名并开启接收。课程 B 只入库，稍后可在「资源管理」分享，不要求开启接收。
- `requestId` 由 1 至 80 个英文字母、数字、下划线或短横线组成。同一密钥下新合集换新编号。断线用相同密钥和原清单重跑，程序从服务端确认的偏移继续。修改文件内容、标题或顺序后复用原编号会被拒绝。
- 脚本最多同时提交 4 个仓库，同一仓库按清单顺序提交。服务端按 Bot 排队，每个进程最多并行处理 4 个 Bot。一个 Bot 被限流不会把它的文件改投给其他 Bot。

### 指定主帖图片和发布目标

请使用随当前版本提供的 [upload_queue.py](upload_queue.py)。旧脚本会漏传指定目标和图片分配，同时填写分类和自动发布时，可能会发到该分类的所有自动目标。

下面的清单将三张图片保存到同一个合集，第一张作为主图，后两张在评论区回复。`targetIds` 使用「发布目标 → 详情 → 目标编号」中的正整数。请替换为实际编号和路径。

```json
[
  {
    "warehouseId": 23,
    "requestId": "island-album-001",
    "autoShare": false,
    "title": "海岛日记",
    "mainPhotoCount": 1,
    "caption": "清晨的海岸，更多照片见评论区。",
    "targetIds": [10],
    "autoPublish": false,
    "paths": ["cover.jpg", "bay.jpg", "sunset.png"]
  }
]
```

- `mainPhotoCount` 可指定前 1 至 10 张图片，数量不足时使用全部。省略或填 0 时，自动发布按模板取图，直接发布默认前 10 张。`caption` 可留空，自定义文案按 UTF-16 计最多 1024 个单元。
- `targetIds` 可填写同一 Bot 下 1 至 100 个不同的已启用目标编号。指定后只处理这些目标，省略时才按分类匹配。请勿传空数组、Telegram 聊天 ID 或 Bot ID。
- 默认保存编排。若需自动发送纯图，目标须有已启用的自动规则，选择「图文混排」模板，并在清单中显式设 `autoPublish: true`。文档形式的 JPG、PNG 图片每张上限 10 MiB。

脚本按清单顺序逐个上传文件，同一份清单中的文件在回复时仍会单发。需要把图片和视频作为同一条相册回复时，可在 Bot 私聊中用 Telegram 的相册功能成组上传。若部分媒体用作主图或未选中，剩余项目仍按原相册分组，只有一项时单发。

### 按分类分发到多个目标

在同一个 Bot 下创建分类、目标、模板和规则。上传清单和 `POST createTgUploadTask` 都可以附带 `categories` 和 `autoPublish`。下例把预览图和视频组成一个合集，入库后先在「TG 发布管理 → 待发布」查看各目标预览。

```json
[
  {
    "warehouseId": 23,
    "requestId": "island-001",
    "title": "海岛日记",
    "autoShare": false,
    "categories": ["旅行", "摄影"],
    "autoPublish": false,
    "paths": ["island/cover.jpg", "island/sunset.png", "island/01.mp4"]
  }
]
```

如果要定时分发，设置 `"autoPublish": true` 并添加 `"scheduledAt": "2030-01-02T12:30:00+08:00"`，替换成带时区的未来时间。预约时间只控制发布，上传随即开始。若到点时文件尚未全部入库，会在入库后排队。重试相同任务请保留原请求编号和预约时间。

分类名须已在此 Bot 下创建，最多 100 项，不带 # 且不可重复。默认只保存分类。若明确设置 `autoPublish: true`，仅命中的自动订阅会入队，人工订阅仍需确认。频道和带分享链接的任务需要启用文件接收器。接收器重启期间会保留这些自动任务，恢复后继续发送。旧清单不会自动对外发布。修改清单需使用新请求编号。上传任务的 `success` 只表示文件已入库，目标发送进度请在「发布队列」和「发布记录」中查看。详见[发布管理](../../aiDoc/frontend-backend/telegram-publishing.md)。

每个群组或频道可在「TG 发布管理 → 分发规则」设置「定时定量」。脚本的 `scheduledAt` 在这些目标上表示最早发布时间。若目标每天 09:00 发 2 帖、17:30 发 3 帖，12:30 预约且已入库的合集最早排到北京时间 17:30，满额顺延。一个合集的预览图加文案算 1 帖，随帖回复的图片和视频不计数。

### 提交和查询

```bash
# 只提交，记下每行返回的任务编号
python3 upload_queue.py jobs.json

# 也可以提交后等待入库，私密终端需要查看链接时才加 --show-link
python3 upload_queue.py jobs.json --wait --timeout 1800 --show-link

# 单独查看仓库 23 的任务 123，不需要原文件或清单
python3 upload_queue.py --status 23 123
python3 upload_queue.py --status 23 123 --wait --show-link
```

`queued` 表示文件已交给后台排队。`--wait` 在每个仓库提交后轮询，进度变化时输出已发文件数，`success` 时输出资源编号。默认等待 1800 秒，超时退出不会取消后台任务。带 `--show-link` 才会打印可用链接。遇到错误脚本返回非零退出码。完成后可用 `unset VAULTDASH_UPLOAD_KEY_23 VAULTDASH_UPLOAD_KEY_45` 清理当前 Shell 的变量。

## 三、自己的程序直接调用 HTTP

默认基址为 `http://127.0.0.1:9034/tgBot/`，路径不加 `/api`。以下请求都带 `X-Upload-Key: <对应仓库密钥>`。服务端校验来源 IP，同一任务只能用创建它的密钥操作。公网经已配置的站点 `/tg-upload/tgBot/` 入口调用，白名单填写调用端公网出口 IP 或 CIDR；支持 IPv4 和 IPv6。JSON 请求使用 `Content-Type: application/json`。检查 HTTP 状态和响应的 `code`，只有 `code == 0` 才读取 `data`，否则查看 `msg`。不要记录请求头或完整的含链接响应。

### 可复现的 3 字节示例

1. `POST createTgUploadTask`，下例文件为 ASCII 文本 `abc`，无换行。实际接入请对每个文件计算完整 SHA-256，填写字节数、纯文件名和 64 位小写十六进制摘要。

```json
{
  "warehouseId": 23,
  "requestId": "demo-001",
  "title": "资料",
  "autoShare": false,
  "items": [{"fileName":"demo.txt","fileSize":3,"sha256":"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}]
}
```

2. 读取响应 `data.ID`，用它替换下文的 123。若状态为 `receiving`，按 `data.files` 中的 `position` 和 `received` 继续。第一次调用 `POST uploadTgFileChunk?id=123&position=1&offset=0`，请求类型为 `application/octet-stream`，正文恰好是 `abc` 三个字节。成功响应的 `data` 为数字 `3`。每片最多 16 MiB，每个文件位置从 1 开始、字节偏移从 0 开始，按返回的偏移继续。
3. 所有文件传完后 `POST completeTgUploadTask`，正文 `{"id":123}`。若创建时已返回 `queued`、`sending` 或 `success`，直接查询结果即可。
4. `GET getTgUploadTask?id=123` 查询状态。`data.files[].received` 是每个文件的断点，`sentFiles/fileCount` 是发送进度。收到 `success` 后读取 `resourceId` 和可选的 `shareUrl`。未自动分享或分享已停用时链接可能为空。

服务端已配置 `VAULTDASH_TG_IMPORT_DIR` 且文件就在服务器上时，创建请求可把 `items` 换成 `"files":["a/01.mp4","a/02.mp4"]`。文件必须位于 `VAULTDASH_TG_IMPORT_DIR/<VaultDash 账号编号>/<仓库编号>/` 下，使用相对路径。两种字段只能选一种。目录导入创建后直接排队，入库前保留原文件。

### 外部账号或 Bot 上传后直接入库

另一个 Telegram 账号或 Bot 已经把媒体发到同一个仓库群时，不需要再次传输文件。上传程序记录每条 Telegram 消息的 message_id，相册消息再记录同一个 media_group_id，所有消息发送成功后调用 POST importTgMessages。接口会让 VaultDash Bot 读取这些消息并登记为一个资源合集，原群消息保留，调用方只需要保存返回的资源编号和分享链接。

请求地址是 http://127.0.0.1:9034/tgBot/importTgMessages，请求头仍使用对应仓库的 X-Upload-Key。请求体中的 messages 按 Telegram 上传顺序填写，同一个 mediaGroupId 的图片和视频会在发布时保持同一组，没有分组标识的消息按单条处理。

requestId 由调用方生成且在同一密钥下唯一，网络重试可复用它，接口不会重复入库。设置 autoPublish 为 true 会在入库完成后按 targetIds 或分类自动加入发布队列。要延迟发布时传未来的 scheduledAt。只入库时设为 false 或省略，之后在 TG 发布管理中预览和发布。

调用方先发送媒体并等待 Telegram 返回消息编号，再一次提交 importTgMessages。接口只接收绑定仓库群中已经存在的消息编号，不接收文件 URL，也不会把外部 Bot 的 file_id 直接写入 VaultDash。需要自动发布时，在发送成功回调里紧接着调用本接口即可。

Bot 先核验私密仓库和管理员身份，随后在同一仓库用 `forwardMessage` 临时转发每条消息。仓库成员可能短暂看到转发。只有群号和新消息编号核对通过才清理副本。原件保留，资源按托管 Bot 的媒体引用发放。受保护内容等不可转发消息无法通过此接口入库。

- 同一 `requestId` 请始终提交原清单，包含消息顺序、分组和发布选项。换清单会被拒绝。旧版记录缺少清单摘要时，先在资源管理中核对已有资源，避免重复提交。
- 成功重试返回原资源。只有本次自动创建的分享启用且未过期时才返回链接。重置后返回该分享的新码，关闭自动分享时不会返回后来创建的链接。
- 正常请求省略 `confirmForward`。若 `msg` 提示「转发回执未确认」，请停止自动重试，按提示中的原消息编号核对仓库。保留原件，人工处理能确认属于这次操作的遗留副本。确认可以重新转发后，用相同的 `requestId` 和原清单重试，仅在请求体顶层增加核对编号。例如提示 `confirmForward=2` 时增加 `"confirmForward": 2`。该编号只对这一次转发有效，再次遇到回执不明须重新核对。服务不会按原消息编号或猜测的编号删除消息。
- Telegram 明确返回限流时，服务按 `retry_after` 限制重试时间。等待后用原清单重试，无需核对编号。对已确认的临时副本，服务会在允许删除的 48 小时内重试清理。超过时限仍未清理的消息需要人工核对。
- 后台只恢复临时副本清理。继续入库时请用原请求重试 `importTgMessages`，复用已保存的媒体进度。处理中断后，未释放的租约最多等待 2 分钟。此接口不使用分片上传的任务编号。
- 首次预约须填写未来的 `scheduledAt`。任务建立后，即使等待限流或人工核对期间已过预约时间，也请保留原 `requestId`、预约时间和清单重试。服务重新核验仓库、分类和目标，入库后按目标的发布规则排队。

### 失败、超时与取消

上传队列核验仓库、管理员或发送文件时遇到 Telegram 限流，会按 `retry_after` 暂停同一 Bot 的上传。截止时间保存在数据库中，重启、取消任务和新任务入队都不会缩短等待时间。其他 Bot 可以继续上传。若仅 Bot 的截止时间写入失败，原任务会保持 `sending` 等到允许重试，此时无法取消。

| 现象或状态 | 处理方法 |
| --- | --- |
| 无法连接 | 检查脚本运行位置、基址、监听地址及网络连接。未配置 `VAULTDASH_TG_UPLOAD_LISTEN` 时独立入口关闭 |
| 密钥或来源 IP 未获授权 | 检查密钥是否已撤销、所属仓库和实际来源 IP。新密钥无法接管旧密钥的任务 |
| `receiving` | 继续分片或重跑原清单，传完再提交 |
| `queued`、`sending` | 等待或稍后再次查询，发送多个文件时可能重新进入队列 |
| `failed` | 查看 `lastError`，修复仓库权限、文件或接收设置后，向 `POST retryTgUploadTask` 提交 `{"id":123}` |
| `uncertain` | Telegram 回执不明，先人工检查仓库。只有确认需要重发且接受可能重复时，才向重试接口传 `{"id":123,"confirm":true}` |
| 取消 | `POST cancelTgUploadTask`，正文 `{"id":123}`。发送中和已成功的任务不能取消。取消只清理本地暂存，已发出的群消息仍保留 |
| `cancelled` | 任务已取消。确需重新导入时核对仓库并用新请求编号创建 |


## 公网来源与反向代理

创建接口密钥时，允许 IP 可填写单个公网或内网 IPv4/IPv6，也可填写 CIDR，每行一项。填写调用电脑或服务器对外的出口 IP；不是 VaultDash 服务器 IP。示例 `203.0.113.8` 或 `203.0.113.0/24` 仅用于说明格式，需要换成实际地址。旧密钥权限不变；要改白名单时创建新密钥并撤销旧密钥。

本机默认基址仍为 `http://127.0.0.1:9034/tgBot/`，远程入口使用站点同一协议、主机和端口，加上 `/tg-upload/tgBot/`。例如管理站点在 `http://103.7.139.87:9033` 时：

```sh
python3 upload_queue.py jobs.json --wait --base-url http://103.7.139.87:9033/tg-upload/tgBot/
```

HTTP 请求可使用该基址加上 `importTgMessages` 或其他上传动作，并携带 `X-Upload-Key`。HTTPS 站点使用对应 HTTPS 基址，脚本会正常验证证书。

部署时将 `upload-proxy.nginx.conf` 放入 Nginx 站点的 server 块，并为 VaultDash API 安装 `upload-proxy.service.conf` systemd drop-in。独立上传监听器保留 `127.0.0.1:9034`。代理覆盖 `X-VaultDash-Upload-IP` 为真实连接来源；只有显式启用 `VAULTDASH_TG_UPLOAD_TRUST_LOOPBACK_PROXY=1` 且请求从回环地址到达时，后端才读取该头。不要透传客户端提供的同名头；`X-Forwarded-For`、`X-Real-IP` 不参与白名单鉴权。

通过 IPv6 连接时，站点还需配置 IPv6 监听，例如 `listen [::]:9033;`，端口与实际站点保持一致。

`/tg-upload/` 仅代理独立上传监听器，后台管理 API 仍使用原登录鉴权，8081 不对外开放。
