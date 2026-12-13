# 本地 Telegram Bot API 与脚本上传

VaultDash 的所有 Bot 都通过本机的 `http://127.0.0.1:8081` 调用 Bot API。检测、资料同步、消息接收、文件上传和领取共用这个服务。连接失败时不会回退到云端。脚本使用 VaultDash 的独立上传入口，无需接触 Bot Token。

## 升级现有 Bot

1. 在旧版先暂停需要迁移的 Bot 的收发，核对在途任务和旧接收服务。已使用本地服务的 Bot 无需再次退出。首次从云端迁入时，按 Telegram 的迁移要求先在原服务执行一次 `logOut`，旧版的「切换到本地服务」会执行该操作。成功后可立即在本地登录，10 分钟内无法重新登录云端。
2. 同一个 Bot 只应登录一个 Bot API 服务。若已有 Webhook 或其他程序，需要让它们也使用同一本地服务，并明确哪个程序接收更新。将 Webhook 迁到本机时，在本地核验并按需重新配置原接收地址。VaultDash 不会删除 Webhook 或自动接管其他服务。
3. 确认本地服务已启动，再升级 VaultDash。新版不读取历史模式和切换标记，不自动向旧服务发请求。已有 Bot、仓库、资源、分享及任务记录保留。旧版已在接收的本地 Bot 会按保存的开关恢复。
4. 在「TG 文件管理 → 接口管理」检测共享服务，在「Bot 管理」逐个检查身份。先验证小文件、已有分享和领取，再恢复批量提交。自动分享需要开启 VaultDash 接收，纯入库可以保留原接收器。

迁移或重建本地 Bot API 后，更新编号可能从较小的值重新开始。接收器发现整批编号都早于上次处理的消息时，会省略 offset 再次核对队首。确认是同一队首后按新编号处理，第一条更新处理成功后才保存新进度。正常重启会保留原进度。迁移验收时，用私聊命令或已有分享确认 Bot 实际回复，并检查领取记录。仅查看「运行中」无法确认消息已处理。请勿另外运行 getUpdates 或清空待处理队列。

## 安装与网络

使用 CMake 和 Ninja 编译 tdlib/telegram-bot-api。安装前准备好本机 systemd 加密凭据。若在新主机使用仅 root 可读的环境文件，可在该主机执行以下命令。原始环境文件和加密凭据都应保存在仓库外。

```sh
sudo install -d -m 0700 /etc/vaultdash
sudo sh -c 'umask 077; sed -n "s/^TELEGRAM_API_HASH=//p" /etc/vaultdash/telegram-bot-api.env | systemd-creds encrypt --with-key=host --name=telegram-api-hash - /etc/vaultdash/telegram-api-hash.cred'
sudo ./deploy/telegram/install.sh /absolute/path/to/telegram-bot-api
```

安装脚本校验加密凭据，安装并启动本地 Bot API 服务，为 VaultDash 安装 systemd 配置，在本地端口就绪后重启 VaultDash。脚本不会代为退出原服务。

- Bot API 只监听回环地址。保持 `--local` 和 `--files-dir`，确保 VaultDash 可读取对应的 `VAULTDASH_TG_FILES_DIR`。目录路径和日志可能包含 Bot 信息，不对外提供。
- 安装配置将 `VAULTDASH_TG_UPLOAD_LISTEN` 设为 `127.0.0.1:9034`，未设置环境变量时独立上传入口关闭。异机脚本请使用 VPN 或受信内网，将监听地址改为对应私网 IP，并在接口密钥中限制来源 IP。该入口直接使用 HTTP，禁止公网转发。不要将 8081 对外开放。
- 保留原有 `VAULTDASH_BOT_KEY_FILE` 与上传暂存目录。多个业务客户端可以共用一个 VaultDash 上传入口。持久化任务所用文件必须在处理该任务的机器上可读。

## 个人账号和批量上传

打开「TG 文件管理 → 接口管理 → 开发文档」或阅读[批量上传开发文档](BATCH_UPLOAD.md)。

- 个人账号私聊目标 Bot，依次发送 `/new 标题`、这一组文件、`/preview`，核对后用 `/done` 保存。已有账号程序可接入 [account_upload.py](account_upload.py)。
- 电脑或服务器上的文件用 [upload_queue.py](upload_queue.py) 和 [JSON 清单](jobs.example.json) 按仓库分流。每个仓库单独授权，在脚本目录执行 `python3 upload_queue.py jobs.json --wait` 查看入库结果。已有任务可用 `python3 upload_queue.py --status 仓库编号 任务编号` 查询。
