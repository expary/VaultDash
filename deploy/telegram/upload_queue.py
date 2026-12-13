"""将 JSON 清单按仓库并行提交到 VaultDash 内网上传接口，重复执行可续传。"""

import argparse
import hashlib
import http.client
import ipaddress
import json
import os
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path


CHUNK_SIZE = 16 * 1024 * 1024
MAX_FILE_SIZE = 2000 * 1024 * 1024


def request(host, port, key, action, body):
    binary = isinstance(body, bytes)
    headers = {
        "X-Upload-Key": key,
        "Content-Type": "application/octet-stream" if binary else "application/json",
    }
    conn = http.client.HTTPConnection(host, port, timeout=300)
    try:
        payload = body if binary else json.dumps(body).encode()
        conn.request("POST", "/tgBot/" + action, payload, headers)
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
    manifest["items"] = [describe(path) for path in paths]
    task = post("createTgUploadTask", manifest)
    task_id = task["ID"]
    status = task["status"]
    if status == "receiving":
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
        status = "queued"
    if status not in ("queued", "sending", "success"):
        raise RuntimeError(f"任务 #{task_id} 状态为 {status}，请在上传任务页核对")
    print(f"仓库 #{job['warehouseId']}  {job['requestId']}  任务 #{task_id}  {status}", flush=True)


def run_queue(args, warehouse, jobs):
    key_name = f"VAULTDASH_UPLOAD_KEY_{warehouse}"
    key = os.getenv(key_name)
    if not key:
        print(f"未设置 {key_name}", file=sys.stderr)
        return False

    def post(action, body):
        return request(args.host, args.port, key, action, body)

    for job in jobs:
        try:
            submit(job, post)
        except (OSError, http.client.HTTPException, ValueError, KeyError, RuntimeError) as exc:
            print(f"仓库 #{warehouse} 暂停在 {job['requestId']}，{exc}", file=sys.stderr)
            return False
    return True


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("manifest", type=Path, help="JSON 任务清单")
    parser.add_argument("--host", default="127.0.0.1", help="上传监听器的回环或内网 IP")
    parser.add_argument("--port", type=int, default=9034)
    args = parser.parse_args()
    address = ipaddress.ip_address(args.host)
    if not address.is_loopback and not any(address in ipaddress.ip_network(net) for net in (
        "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"
    )):
        parser.error("仅可使用回环或内网 IP")
    jobs = json.loads(args.manifest.read_text(encoding="utf-8"))
    if not isinstance(jobs, list) or not jobs:
        parser.error("清单应为非空任务数组")
    queues = {}
    for job in jobs:
        if (not isinstance(job, dict) or type(job.get("warehouseId")) is not int
                or job["warehouseId"] <= 0 or not isinstance(job.get("requestId"), str)
                or not job["requestId"] or not isinstance(job.get("autoShare"), bool)
                or not isinstance(job.get("paths"), list) or not 1 <= len(job["paths"]) <= 1000
                or not all(isinstance(p, str) and p for p in job["paths"])):
            parser.error("每项需要 warehouseId、固定 requestId、布尔值 autoShare 和 1 至 1000 个文件路径 paths")
        queues.setdefault(job["warehouseId"], []).append(job)
    with ThreadPoolExecutor(max_workers=4) as workers:
        results = [workers.submit(run_queue, args, w, batch) for w, batch in queues.items()]
        return 0 if all(future.result() for future in results) else 1


if __name__ == "__main__":
    sys.exit(main())
