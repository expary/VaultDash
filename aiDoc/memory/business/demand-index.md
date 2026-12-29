# 业务需求索引

## Active

## Done

- [上传接口连接详情](done/telegram-upload-connection-details.md)（2026-12-29）接口详情默认展示直接入库，提供连接地址、鉴权及所选仓库的 JSON、cURL 和脚本示例，支持复制。
- [上传接口支持公网来源 IP](done/telegram-public-upload-ips.md)（2026-12-29）白名单支持公网 IPv4/IPv6 和 CIDR，通过现有站点的独立上传路径访问，并保留密钥及真实来源校验。
- [TG 文件管理批量删除](done/telegram-batch-delete.md)（2026-12-29）资源、分享和领取记录支持批量删除与事务回滚；按用户最新要求，资源删除仅清理本地目录和分享，保留 Telegram 消息，并兼容旧版待删除记录。
- [Telegram Bot 审计修复](done/telegram-audit-recovery.md)（2026-12-25）修复分页续领、回执结算、预约导入、频道统计、私聊转存和上传限流的恢复问题。
- [Telegram 运营看板](done/telegram-dashboard.md)（2026-12-27）按账号和 Bot 展示频道人数、主帖表现和趋势，修复缓存命中后残留的失败提示。

- [Telegram 评论领取与上传可靠性修复](done/telegram-reliability.md)（2026-12-23）补发待确认主帖的有效评论，支持同帖续领、换码释放名额、导入回执核对与断点清理、发布详情同步。
- [构建和测试后自动清理临时目录](done/build-cleanup.md)（2026-12-23）本地构建和测试按任务隔离并清理临时文件，保留交付产物和共享缓存。
- [Telegram 频道评论关键词私发](done/telegram-comment-links.md)（2026-12-23）按评论逐条私发可复制的本人专属链接，支持重复评论、首次启动补领和自动删除 Bot 临时回复。
- [讨论组资源分享链接实发测试](done/telegram-discussion-link-test.md)（2026-12-16）按用户要求在频道主帖的讨论组评论内发送标题和资源链接，人工实发与回复关系核验成功，自动模板尚未扩展。
- [Telegram 外部消息直接入库](done/telegram-import-messages.md)（2026-12-19）外部账号或 Bot 上传到同一仓库群后通过消息编号直接入库，支持图片视频混合相册、幂等重试、自动分享和自动发布。
- [本地 Telegram 媒体无扩展名兼容](done/telegram-extensionless-media.md)（2026-12-16）兼容本地 Bot API 返回的无扩展名缓存文件，恢复发布预览及媒体读取，保留 Bot 目录和文件访问校验。
- [Telegram 菜单图标优化](done/telegram-menu-icons.md)（2026-12-16）统一 Telegram、Bot、文件和发布图标，兼容已有默认菜单并保留自定义图标，检查深浅主题与侧栏折叠效果。
- [Telegram 回复保留原始相册](done/telegram-reply-albums.md)（2026-12-14）同组图片和视频按入库顺序一起回复，单发文件保持独立，队列可整组核对。
- [后台启动异常恢复](done/web-startup-retry.md)（2026-12-14）首次加载失败或长时间等待时显示重试入口，并保留原页面地址。
- [Telegram 群组和频道头像与名称同步](done/telegram-chat-identity.md)（2026-12-14）发布管理和文件管理中的群组、频道及关联讨论组显示头像，名称和头像跟随 Bot 管理同步。
- [Telegram 上传时指定主帖图文、评论和目标频道](done/telegram-publish-media.md)（2026-12-14）支持纯图片合集，私聊或脚本指定前几张做主图，后台逐图编排并确认目标。
- [Telegram 补查关联频道和讨论组](done/telegram-linked-channel-discovery.md)（2026-12-14）同步时核验关联双方，接收频道新帖或编辑事件时补查遗漏的频道。
- [Telegram 按群组和频道定时定量发布](done/telegram-publish-schedule.md)（2026-12-14）每个目标独立安排每天的时点和主帖数量，随帖回复不计数，满额顺延。
- [Telegram 频道与群组视频发布](done/telegram-channel-group-publishing.md)（2026-12-14）一个 Bot 收件、一个群存原件，按指定或全部分类向频道评论或群内回复分发视频，支持 Bot 多选、仅入库、定时、去重和中断恢复。
- [Bot 与 TG 文件管理弹窗和右侧抽屉](done/telegram-detail-layout.md)（2026-12-14）统一弹层标准和生成模板，资源详情优先展示目录，设置按用途分组。
- [Bot 管理和 TG 文件管理统一排版](done/telegram-management-layout.md)（2026-12-14）共用固定列、紧凑样式和操作菜单，按分享统计领取人数，新增浏览器回归检查与开发示例。
- [Telegram 批量上传与接口管理](done/telegram-batch-guide.md)（2026-12-14）移除上传任务标签，隐藏撤销密钥，精简列表，新增弹窗文档、账号上传示例和脚本结果查询。
- [Telegram 领取记录仅显示最新一次](done/telegram-latest-deliveries.md)（2026-12-14）按用户和分享链接展示最新进度，保留历史与计数。
- [Telegram 文件管理紧凑列表](done/telegram-compact-lists.md)（2026-12-14）收紧资源、分享、领取记录和筛选区，保留常用操作与状态。
- [Telegram 连续发放节奏](done/telegram-delivery-pacing.md)（2026-12-14）少量文件维持原速，同一收件人连续收到多条后短暂停顿，再自动继续。
- [Telegram 上传管理员头像与免审加入码](done/telegram-upload-invite.md)（2026-12-14）管理员和待审用户头像、直接移除、六位码免审加入，修复本地服务下资源上传者头像缺失。
- [Telegram 上传权限申请与审批](done/telegram-upload-approval.md)（2026-12-14）私聊隐藏命令静默申请，文件管理设置内直接审批，仅允许时回复「通过」。
- [Telegram 文件机器人迁移后恢复接收](done/telegram-receiver-offset.md)（2026-12-14）核对重新编号的本地消息队列，恢复私聊和文件领取，保留正常重启进度。
- [Telegram 多 Bot 上传队列](done/telegram-upload-routing.md)（2026-12-14）脚本按资源指定仓库，跨 Bot 并行上传，区分接收冲突原因。
- [Telegram Bot 统一使用本地服务](done/telegram-local-only.md)（2026-12-14）所有 Bot 仅连接本地服务，移除云端模式及切换入口。

- [修复 Dependabot 依赖告警](done/dependabot-remediation.md)（2026-12-14）升级后端依赖，替换前端旧依赖并验证相关功能。

- [本地批量上传原文件接入方案](done/telegram-local-upload-plan.md)（2026-12-13）评估原生部署本地 Bot API、接入现有文件仓库和批量上传 50 至 2000 MB 原件的方式，另评估 4 GB 方案，未切换线上 Bot。
- [Telegram Bot 文件管理与分享](done/telegram-bot-files.md)（2026-12-13）私密群存储与多批文件分享，在「TG 文件管理」统一管理仓库、资源、分享和领取记录，展示群头像和 Bot 占用状态，防止重复绑定。上传管理员通过分享 ID 追加文件，资源列表显示最初上传者的头像和姓名。接收设置支持「更新机器人键盘」并显示更新结果。
- [GitHub 持续集成与依赖更新](done/github-ci-dependabot.md)（2026-12-13）在推送和 PR 时测试并构建项目，每周检查 Go、npm 和 GitHub Actions 依赖。
- [VaultDash 品牌与 Telegram Bot 暂存](done/telegram-bots.md)（2026-12-13）按账号管理多个 Bot，检测 Token，同步资料，在详情中展示群聊与频道的头像、人数、可见性、身份和权限。前后端接口及命名已按框架规范统一。
