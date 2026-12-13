# 修复 Dependabot 依赖告警

2026-12-14 根据 GitHub Dependabot 已报告的 1 条 Go 告警和 51 条前端告警更新依赖。验收时在默认分支逐项核对原告警的修复状态。

- 后端通过 PR #9 将 `github.com/klauspost/compress` 升级到 v1.20.2。全量 Go 测试、Telegram 插件的 `go vet` 和服务端编译通过。
- 前端移除未使用的 Vue CLI、npm 和旧加载器，更新扫码组件与 ESLint。表单设计器从源码加载，复用公告富文本编辑器，导出的 Vue 模板按需引入 `FormEditor`，保留禁用设置。AI 页面预览使用 Vue 3 编译器和独立的沙箱 iframe。
- 本地打包、Docker 构建与 CI 统一使用 `npm ci`。升级表单设计器时需保留本地编辑器适配和对 `js-beautify` 间接依赖的版本约束，直到上游更新相关依赖。
- 本地验证通过依赖树检查、ESLint、生产构建和 Docker 构建。使用模拟接口在 Chromium 的开发和生产模式下验证页面预览、表单导出、公告编辑及上传二维码内容。
