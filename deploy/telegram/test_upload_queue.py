"""Validate publication options without contacting the upload listener."""

import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import upload_queue


class UploadPublishTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        photo = self.root / "cover.jpg"
        photo.write_bytes(b"test")
        self.job = {"warehouseId": 23, "requestId": "sample", "autoShare": False,
                    "title": "海岛日记", "paths": [str(photo)]}

    def test_manifest_opt_in(self):
        manifests = []

        def post(action, body):
            self.assertEqual("createTgUploadTask", action)
            manifests.append(body)
            return {"ID": 1, "status": "success"}

        upload_queue.submit(self.job, post)
        self.assertNotIn("categories", manifests[0])
        self.assertNotIn("autoPublish", manifests[0])
        self.assertNotIn("scheduledAt", manifests[0])
        self.assertTrue({"caption", "mainPhotoCount", "targetIds"}.isdisjoint(manifests[0]))
        upload_queue.submit({**self.job, "categories": ["摄影", "旅行"], "autoPublish": True,
                             "scheduledAt": "2030-01-02T12:30:00+08:00"}, post)
        self.assertEqual(["摄影", "旅行"], manifests[1]["categories"])
        self.assertTrue(manifests[1]["autoPublish"])
        self.assertEqual("2030-01-02T12:30:00+08:00", manifests[1]["scheduledAt"])
        self.assertFalse(manifests[1]["autoShare"])
        self.assertNotIn("paths", manifests[1])
        options = {"targetIds": [5], "autoPublish": True, "caption": "主帖\n海边", "mainPhotoCount": 1}
        upload_queue.submit({**self.job, **options}, post)
        for key, value in options.items():
            self.assertEqual(value, manifests[2][key])
        self.assertNotIn("categories", manifests[2])

    def test_reject_invalid_publish_before_sending(self):
        path = self.root / "jobs.json"
        auto = {"autoPublish": True, "categories": ["摄影"]}
        for options in ({"scheduledAt": "2030-01-02T12:30:00Z"},
                        {**auto, "scheduledAt": "2030-01-02T12:30:00"},
                        {**auto, "scheduledAt": "2030-02-30T12:30:00Z"},
                        {**auto, "scheduledAt": 123}, {"autoPublish": True}, {"autoPublish": "false"},
                        {"targetIds": []}, {"targetIds": [0]}, {"targetIds": [1, 1]}, {"targetIds": [True]},
                        {"targetIds": [-100123]}, {"targetIds": "1"}, {"mainPhotoCount": -1}, {"mainPhotoCount": True},
                        {"mainPhotoCount": 11}, {"caption": "🎉" * 513}, {"caption": 123},
                        {"categories": "摄影"}, {"categories": [""]}, {"categories": [3]}):
            with self.subTest(options=options):
                path.write_text(json.dumps([{**self.job, **options}]), encoding="utf-8")
                with patch("sys.argv", ["upload_queue.py", str(path)]), patch("upload_queue.run_queue") as run:
                    with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                        upload_queue.main()
                    run.assert_not_called()
