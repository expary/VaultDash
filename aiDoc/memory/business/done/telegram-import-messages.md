# Telegram 外部消息直接入库

（2026-12-19）新增 POST /tgBot/importTgMessages。外部账号或 Bot 将图片、视频发送到已绑定的仓库群后，只需提交消息编号即可登记资源合集，媒体本体不经 VaultDash 服务器重新上传。

- messages 按原始发送顺序传递，消息可混合图片和视频。
- 相同 mediaGroupId 的消息保留为同一相册组，没有分组标识的消息按单条处理。
- requestId 在同一仓库密钥下幂等，网络重试不会重复复制消息或创建资源。
- autoShare 控制是否生成分享链接，autoPublish、categories、targetIds 和 scheduledAt 控制入库后的自动发布。
- VaultDash Bot 使用 copyMessage 获取自身可用的媒体引用，并删除临时副本，原始仓库消息保留。
