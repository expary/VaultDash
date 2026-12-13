"""从已授权的 Telethon 1.x 个人账号私聊 VaultDash 文件 Bot。用法见 BATCH_UPLOAD.md。"""

import asyncio
import re
from pathlib import Path


async def upload_collection(client, bot, title, paths, *, timeout=120):
    """一次新建一个纯文件合集。调用方负责同一账号、同一 Bot 串行调用。"""
    files = [Path(path) for path in paths]
    if not files or not all(path.is_file() and path.stat().st_size for path in files):
        raise ValueError("请提供一组本地非空文件")
    title = title.strip()
    if not title or len(title) > 128 or len(title.splitlines()) != 1:
        raise ValueError("请提供 1 至 128 个字符的单行标题")
    peer = await client.get_entity(bot)
    if not getattr(peer, "bot", False):
        raise ValueError("目标必须是文件 Bot")

    async def wait_for_reply(after_id, notice_id=None, saved=False):
        # Bot 通常编辑进度消息。保存时若原消息不可编辑，也可能另发一条。
        async with asyncio.timeout(timeout):
            while True:
                messages = []
                if notice_id is not None:
                    messages.append(await client.get_messages(peer, ids=notice_id))
                if notice_id is None or saved:
                    messages.extend(await client.get_messages(peer, min_id=after_id, limit=5))
                for msg in messages:
                    if not msg or msg.out:
                        continue
                    text = msg.raw_text or ""
                    if text.startswith(("已有收录中的合集", "你没有上传管理权限", "没有正在收录的合集")):
                        raise RuntimeError(text)
                    if not text.startswith(title + "\n"):
                        continue
                    progress = re.match(r"(已收录|已保存) (\d+) 个文件，", text[len(title) + 1:])
                    if not progress:
                        continue
                    count = int(progress[2])
                    expected = len(files) if notice_id is not None else 0
                    if count > expected:
                        raise RuntimeError("收录数超过预期，请在私聊中核对草稿")
                    if count == expected and progress[1] == ("已保存" if saved else "已收录"):
                        return msg
                await asyncio.sleep(3)

    start = await client.send_message(peer, "/new " + title, parse_mode=None)
    notice = await wait_for_reply(start.id)
    for index, path in enumerate(files):
        if index:
            await asyncio.sleep(1)
        await client.send_file(peer, str(path), force_document=True)
    await client.send_message(peer, "/preview")
    await wait_for_reply(start.id, notice.id)
    done = await client.send_message(peer, "/done")
    result = await wait_for_reply(done.id, notice.id, saved=True)
    code = re.search(r"^分享 ID (R_[A-Za-z0-9_-]+)$", result.raw_text, re.M)
    link = re.search(r"^https://t\.me/\w+\?start=R_[A-Za-z0-9_-]+$", result.raw_text, re.M)
    if not code:
        raise RuntimeError("合集已保存，请在分享管理核对分享 ID")
    return {"shareId": code[1], "shareUrl": link[0] if link else None}
