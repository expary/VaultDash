"""将 JSON 清单按仓库并行提交到 VaultDash 上传接口，重复执行可续传。"""

import argparse
import hashlib
import http.client
import ipaddress
import json
import os
import re
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime
from pathlib import Path
from urllib.parse import urlsplit


CHUNK_SIZE = 16 * 1024 * 1024
MAX_FILE_SIZE = 2000 * 1024 * 1024


def parse_base_url(value):
    endpoint = urlsplit(value)
    if (endpoint.scheme not in ("http", "https") or not endpoint.hostname
            or endpoint.username is not None or endpoint.password is not None
            or endpoint.query or endpoint.fragment or any(c.isspace() for c in value)
            or (endpoint.port is not None and not 1 <= endpoint.port <= 65535)):
        raise ValueError("请填写有效的 HTTP 或 HTTPS 上传基址，不含密钥、查询参数和片段")
    return endpoint


def request(host, port, key, action, body=None, *, base_url=None):
    binary = isinstance(body, bytes)
    headers = {
        "X-Upload-Key": key,
        "Content-Type": "application/octet-stream" if binary else "application/json",
    }
    prefix = "/tgBot/"
    connection = http.client.HTTPConnection
    if base_url:
        endpoint = parse_base_url(base_url)
        host, port = endpoint.hostname, endpoint.port
        prefix = endpoint.path.rstrip("/") + "/"
        if endpoint.scheme == "https":
            connection = http.client.HTTPSConnection
    conn = connection(host, port, timeout=300)
    try:
        payload = body if binary or body is None else json.dumps(body).encode()
        conn.request("GET" if body is None else "POST", prefix + action, payload, headers)
        response = conn.getresponse()
        if response.status != 200:
            raise RuntimeError(f"HTTP {response.status}")
        result = json.load(response)
        if result["code"] != 0:
            raise RuntimeError(result["msg"])
        return result["data"]
    finally:
        conn.close()


def describe(path):
    if not path.is_file() or not 0 < path.stat().st_size <= MAX_FILE_SIZE:
        raise ValueError(f"请检查文件和 2000 MB 上限 {path}")
    with path.open("rb") as src:
        digest = hashlib.file_digest(src, "sha256").hexdigest()
    return {"fileName": path.name, "fileSize": path.stat().st_size, "sha256": digest}


def submit(job, post):
    paths = [Path(name) for name in job["paths"]]
    manifest = {k: job[k] for k in ("warehouseId", "requestId", "autoShare")}
    manifest["title"] = job.get("title", "")
    for key in ("categories", "autoPublish", "scheduledAt", "targetIds", "mainPhotoCount", "caption"):
        if key in job:
            manifest[key] = job[key]
    manifest["items"] = [describe(path) for path in paths]
    task = post("createTgUploadTask", manifest)
    task_id = task["ID"]
    if task["status"] == "receiving":
        for path, remote in zip(paths, task["files"], strict=True):
            offset = remote["received"]
            with path.open("rb") as src:
                src.seek(offset)
                while chunk := src.read(CHUNK_SIZE):
                    action = (f"uploadTgFileChunk?id={task_id}"
                              f"&position={remote['position']}&offset={offset}")
                    confirmed = post(action, chunk)
                    if confirmed != offset + len(chunk):
                        raise RuntimeError("分片偏移不一致，请重新运行清单核对进度")
                    offset = confirmed
        post("completeTgUploadTask", {"id": task_id})
        task["status"] = "queued"
    return task


def report(task, show_link):
    line = (f"仓库 #{task['warehouseId']}  {task['requestId']}  任务 #{task['ID']}  "
            f"{task['status']}  已发 {task['sentFiles']}/{task['fileCount']}")
    if task["resourceId"]:
        line += f"  资源 #{task['resourceId']}"
    if show_link and task.get("shareUrl"):
        line += "  " + task["shareUrl"]
    if task["status"] in ("failed", "uncertain", "cancelled"):
        raise RuntimeError(line + "  " + (task.get("lastError") or "请核对任务状态"))
    print(line, flush=True)


def run_queue(args, warehouse, jobs):
    key_name = f"VAULTDASH_UPLOAD_KEY_{warehouse}"
    key = os.getenv(key_name)
    if not key:
        print(f"未设置 {key_name}", file=sys.stderr)
        return False

    def call(action, body=None):
        return request(args.host, args.port, key, action, body, base_url=args.base_url)

    pending = {}
    label = ""
    try:
        # 同一仓库先按清单顺序提交，再轮询，避免等待前一项入库才提交下一项。
        for job in jobs:
            label = job["requestId"]
            task = submit(job, call)
            report(task, args.show_link)
            if args.wait and task["status"] != "success":
                pending[task["ID"]] = (task["status"], task["sentFiles"])
        if args.status:
            pending[args.status[1]] = None
        deadline = time.monotonic() + args.timeout
        while pending:
            for task_id in list(pending):
                label = f"任务 #{task_id}"
                task = call(f"getTgUploadTask?id={task_id}")
                progress = (task["status"], task["sentFiles"])
                if pending[task_id] != progress:
                    report(task, args.show_link)
                if not args.wait or task["status"] == "success":
                    del pending[task_id]
                elif task["status"] == "receiving":
                    raise RuntimeError("请用原清单继续上传文件")
                else:
                    pending[task_id] = progress
            if pending:
                remaining = deadline - time.monotonic()
                if remaining <= 0:
                    label = "任务 " + ", ".join(map(str, pending))
                    raise RuntimeError("等待超时，后台仍会处理，可用 --status 查询")
                time.sleep(min(3, remaining))
        return True
    except (OSError, http.client.HTTPException, ValueError, KeyError, RuntimeError) as exc:
        print(f"仓库 #{warehouse} 暂停在 {label}，{exc}", file=sys.stderr)
        return False


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("manifest", type=Path, nargs="?", help="JSON 任务清单")
    parser.add_argument("--status", type=int, nargs=2, metavar=("仓库编号", "任务编号"), help="只查询已有任务")
    parser.add_argument("--wait", action="store_true", help="等待任务入库并显示进度")
    parser.add_argument("--timeout", type=int, default=1800, help="每个仓库提交后的轮询等待秒数，默认 1800")
    parser.add_argument("--show-link", action="store_true", help="显示已生成的分享链接，请勿用于公开日志")
    parser.add_argument("--host", default="127.0.0.1", help="直连上传监听器的 IP")
    parser.add_argument("--port", type=int, default=9034)
    parser.add_argument("--base-url", help="完整上传基址，如 https://example.com/tg-upload/tgBot/，覆盖 --host 和 --port")
    args = parser.parse_args()
    if bool(args.manifest) == bool(args.status) or (args.status and min(args.status) <= 0):
        parser.error("请指定清单，或使用 --status 仓库编号 任务编号")
    if args.timeout <= 0 or not 1 <= args.port <= 65535:
        parser.error("等待秒数必须为正数，端口应在 1 至 65535 之间")
    if args.base_url:
        try:
            parse_base_url(args.base_url)
        except ValueError as exc:
            parser.error(str(exc))
    else:
        try:
            address = ipaddress.ip_address(args.host)
        except ValueError:
            parser.error("请填写有效的服务器 IP，域名请使用 --base-url")
        if address.is_unspecified or address.is_multicast or address.is_link_local:
            parser.error("请填写可连接的服务器 IP")
    if args.status:
        return 0 if run_queue(args, args.status[0], []) else 1
    try:
        jobs = json.loads(args.manifest.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        parser.error(f"无法读取任务清单，{exc}")
    if not isinstance(jobs, list) or not jobs:
        parser.error("清单应为非空任务数组")
    queues = {}
    for job in jobs:
        if (not isinstance(job, dict) or type(job.get("warehouseId")) is not int
                or job["warehouseId"] <= 0 or not isinstance(job.get("requestId"), str)
                or not re.fullmatch(r"[A-Za-z0-9_-]{1,80}", job["requestId"])
                or not isinstance(job.get("title", ""), str) or len(job.get("title", "")) > 128
                or not isinstance(job.get("autoShare"), bool)
                or not isinstance(job.get("autoPublish", False), bool)
                or not isinstance(job.get("categories", []), list)
                or len(job.get("categories", [])) > 100
                or not all(isinstance(v, str) and 1 <= len(v) <= 32 for v in job.get("categories", []))
                or ("targetIds" in job and (not isinstance(job["targetIds"], list)
                    or not 1 <= len(job["targetIds"]) <= 100
                    or not all(type(v) is int and v > 0 for v in job["targetIds"])
                    or len(set(job["targetIds"])) != len(job["targetIds"])))
                or type(job.get("mainPhotoCount", 0)) is not int or not 0 <= job.get("mainPhotoCount", 0) <= 10
                or not isinstance(job.get("caption", ""), str) or len(job.get("caption", "").encode("utf-16-le")) > 2048
                or (job.get("autoPublish") and not (job.get("categories") or job.get("targetIds")))
                or not isinstance(job.get("paths"), list) or not 1 <= len(job["paths"]) <= 1000
                or not all(isinstance(p, str) and p for p in job["paths"])):
            parser.error("请检查 warehouseId、requestId（1 至 80 位英文、数字、短横线或下划线）、"
                         "title（最多 128 字）、布尔值 autoShare、分类 categories、目标 targetIds、主图数量 mainPhotoCount、文案 caption、自动发布 autoPublish 及 paths（1 至 1000 个文件路径）")
        if "scheduledAt" in job:
            stamp = job["scheduledAt"]
            if (not job.get("autoPublish") or not isinstance(stamp, str)
                    or not re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:[.][0-9]{1,9})?(?:Z|[+-][0-9]{2}:[0-9]{2})", stamp)):
                parser.error("scheduledAt 要求开启自动发布，并使用带时区的 RFC 3339 时间")
            try:
                datetime.fromisoformat(stamp.replace("Z", "+00:00"))
            except ValueError:
                parser.error("请检查 scheduledAt 的日期和时间")
        queues.setdefault(job["warehouseId"], []).append(job)
    with ThreadPoolExecutor(max_workers=4) as workers:
        results = [workers.submit(run_queue, args, w, batch) for w, batch in queues.items()]
        return 0 if all(future.result() for future in results) else 1


if __name__ == "__main__":
    sys.exit(main())
