# Telegram 外部消息直接入库

（2026-12-19）新增 POST /tgBot/importTgMessages。外部账号或 Bot 将图片、视频发送到已绑定的仓库群后，只需提交消息编号即可登记资源合集，媒体本体不经 VaultDash 服务器重新上传。

- messages 按原始发送顺序传递，消息可混合图片和视频。
- 相同 mediaGroupId 的消息保留为同一相册组，没有分组标识的消息按单条处理。
- 同一仓库密钥下的 requestId 绑定导入清单。用原清单重试会复用已保存的媒体进度，成功后只返回原资源和本次创建的分享。转发回执不明时，先人工核对仓库，再用原清单和本次 confirmForward 编号继续。
- autoShare 控制是否生成分享链接，autoPublish、categories、targetIds 和 scheduledAt 控制入库后的自动发布。
- VaultDash Bot 在同一私密仓库使用 `forwardMessage` 获取自身可用的媒体引用，删除核验过的临时副本，保留原件。受保护等不可转发消息不能使用该接口。`copyMessage` 只返回消息编号，无法取得媒体引用。
