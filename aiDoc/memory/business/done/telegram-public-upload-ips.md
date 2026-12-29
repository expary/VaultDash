# 上传接口支持公网来源 IP

2026-12-29。

- 用户希望在接口密钥中填写公网 IP，不再限于本机或内网。白名单支持 IPv4、IPv6 和 CIDR，按规范网段保存。仍要求有效仓库密钥且来源地址在白名单内，撤销和任务归属限制保留。
- 独立上传监听器继续默认绑定 127.0.0.1:9034。公网通过管理站点的 /tg-upload/tgBot/ 路径访问，仅转发已有七个上传动作，不开放本地 Bot API 或管理接口。
- 只有显式启用 VAULTDASH_TG_UPLOAD_TRUST_LOOPBACK_PROXY=1 时，回环来源才可提供单值 X-VaultDash-Upload-IP。Nginx 覆盖该头为真实连接地址；普通转发头不参与授权，非回环来源的伪造头无效。
- Python 脚本支持 --base-url 指定 HTTP/HTTPS 完整上传基址，原 --host/--port 继续可用。创建密钥页面、开发文档和调用示例同步更新。

2026-12-29 14:40 UTC 已部署到现有 9033 站点，上传基址为 `http://103.7.139.87:9033/tg-upload/tgBot/`，站点同时监听 IPv4 和 IPv6。通过实际公网 IPv4、IPv6 来源验证 CIDR 白名单授权，确认伪造转发头、白名单外来源、错误及已撤销密钥均被拒绝；临时验证密钥及关联调用记录已清理。完整 Telegram 插件竞态回归、Go vet、11 项 Python 测试、管理页与看板浏览器检查和前后端构建通过。回滚备份及部署前数据库快照保存在 `/var/backups/vaultdash/public-upload-20261229.w64vNT2l/`，应用回退脚本为该目录下的 `rollback.sh`。
