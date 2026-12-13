# Telegram Bot 统一使用本地服务

2026-12-14，状态为 done。

- 所有 Bot 使用本地 Bot API 服务，移除官方云端选项、切换接口与回退逻辑。在独立分支 codex/telegram-local-only 开发。
- 涉及 Bot 检测和资料、群聊、文件接收与发放、上传任务、接口管理、接口权限和部署说明。保留已有 Bot、仓库、分享及任务数据。
- 使用隔离数据库和模拟 Bot API 验证，不操作线上 Bot。
- 本地服务状态统一通过 GET /tgBot/getTgBotEndpoint 查询，单文件上限 2000 MB。升级时忽略旧状态，移除切换 API 及其授权，保留数据。首次迁移请先按 deploy/telegram/README.md 在原服务退出。
- 全量 Go 测试、插件竞态测试和静态检查、前后端构建、浏览器状态和超限校验、systemd 配置校验通过。没有部署或迁移真实 Bot。
