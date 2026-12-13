# GitHub 持续集成与依赖更新

2026-12-13 为 VaultDash 配置 GitHub Actions 和 Dependabot，参考 TG_Panel 的三类依赖更新。

- `.github/workflows/ci.yml` 在推送到 `main`、提交或更新 PR 时运行，也支持手动触发。Go 与 Vue 两项任务并行执行，使用 GitHub 托管的 Ubuntu 环境，仓库权限为只读。
- 后端从 `server/go.mod` 读取 Go 版本，运行全量 Go 测试、Telegram 插件的 `go vet` 和服务端编译。前端使用 Node.js 22，按 `web/package-lock.json` 执行 `npm ci`，运行 Telegram 插件的 ESLint 检查和全站生产构建。变更 npm 依赖时同步提交锁文件。
- `.github/dependabot.yml` 每周一北京时间 09:00 检查 `/server` 的 Go 模块、`/web` 的 npm 依赖和仓库中的 GitHub Actions。Go 与 npm 的次版本及补丁版本分别按生态合并，主版本单独提 PR。Actions 变更合并为一组。
- 更新 PR 由维护者决定是否合并。工作流无需 Docker、部署凭据或真实 Bot 数据，不会部署到在线服务器。
