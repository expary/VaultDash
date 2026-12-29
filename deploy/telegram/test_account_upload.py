"""不连接 Telegram，通过模拟的账号客户端核对私聊收录流程。"""

import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

from account_upload import upload_collection


class AccountUploadTest(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.files = [Path(folder.name, f"{i}.txt") for i in (1, 2)]
        for file in self.files:
            file.write_text("example", encoding="utf-8")
        self.client = AsyncMock()
        self.client.get_entity.return_value = SimpleNamespace(bot=True)
        self.client.send_message.side_effect = [SimpleNamespace(id=i) for i in (5, 9, 10)]
        self.draft = SimpleNamespace(id=6, out=False, raw_text="课程 A\n已收录 0 个文件，0 B")
        self.preview = SimpleNamespace(id=6, out=False, raw_text="课程 A\n已收录 2 个文件，14 B")
        self.result = SimpleNamespace(id=6, out=False, raw_text=(
            "课程 A\n已保存 2 个文件，14 B\n分享 ID R_demo\n\n分享链接\nhttps://t.me/test_bot?start=R_demo"))

    @patch("account_upload.asyncio.sleep", new_callable=AsyncMock)
    async def test_edit_and_fallback(self, _sleep):
        for fallback in (False, True):
            with self.subTest(fallback=fallback):
                self.client.reset_mock()
                self.client.send_message.side_effect = [SimpleNamespace(id=i) for i in (5, 9, 10)]
                self.client.get_messages.side_effect = [
                    [self.draft], [], self.draft, [], self.preview,
                    [self.result] if fallback else [], self.preview if fallback else self.result]
                result = await upload_collection(self.client, "@test_bot", "课程 A", self.files)
                self.assertEqual(result["shareUrl"], "https://t.me/test_bot?start=R_demo")
                self.assertEqual(result["shareId"], "R_demo")
                self.assertEqual([c.args[1] for c in self.client.send_message.await_args_list],
                                 ["/new 课程 A", "/preview", "/done"])
                self.assertEqual([c.args[1] for c in self.client.send_file.await_args_list],
                                 [str(p) for p in self.files])

    async def test_incomplete_draft_never_saved(self):
        self.client.get_messages.side_effect = [[self.draft], [], self.draft]
        with self.assertRaises(TimeoutError):
            await upload_collection(self.client, "@test_bot", "课程 A", self.files[:1], timeout=0.05)
        self.assertEqual(self.client.send_message.await_count, 2)
        self.assertEqual(self.client.send_message.await_args.args[1], "/preview")

    async def test_replacement_preview_is_tracked_through_save(self):
        self.preview.id = self.result.id = 11
        self.client.send_message.side_effect = [SimpleNamespace(id=i) for i in (5, 9, 12)]
        self.client.get_messages.side_effect = [[self.draft], [self.preview], self.draft, [], self.result]
        result = await upload_collection(self.client, "@test_bot", "课程 A", self.files, timeout=0.1)
        self.assertEqual(result["shareId"], "R_demo")
        reads = self.client.get_messages.await_args_list
        self.assertEqual(reads[1].kwargs["min_id"], 9)
        self.assertEqual(reads[4].kwargs["ids"], 11)

    async def test_preview_error_stops_before_done(self):
        error = SimpleNamespace(id=11, out=False, raw_text="没有正在收录的合集，请先发送 /new。")
        self.client.get_messages.side_effect = [[self.draft], [error], None]
        with self.assertRaisesRegex(RuntimeError, "没有正在收录的合集"):
            await upload_collection(self.client, "@test_bot", "课程 A", self.files[:1], timeout=0.1)
        self.assertEqual(self.client.send_message.await_count, 2)

    async def test_reject_non_bot(self):
        self.client.get_entity.return_value = SimpleNamespace(bot=False)
        with self.assertRaises(ValueError):
            await upload_collection(self.client, "@personal_account", "课程 A", self.files)
        self.client.send_message.assert_not_awaited()
        self.client.send_file.assert_not_awaited()

    async def test_existing_draft_stops_upload(self):
        self.draft.raw_text = "已有收录中的合集，请先保存或取消。"
        self.client.get_messages.return_value = [self.draft]
        with self.assertRaises(RuntimeError):
            await upload_collection(self.client, "@test_bot", "课程 A", self.files)
        self.client.send_file.assert_not_awaited()
