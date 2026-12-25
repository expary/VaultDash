# 构建临时目录

用户希望节约服务器空间。每次编译、测试或生成文档都要清理本次任务的临时文件，失败或中断时也要检查有无残留。

- 从仓库根目录运行 `make build-web-local`、`make build-server-local`、`make doc` 和 `make plugin` 时自动使用独立临时目录。插件压缩成功后才替换同名 ZIP 文件。
- 直接执行前端生产构建和管理页测试时，Vite 也会使用独立缓存。修改清理逻辑后，运行 `make test-build-cleanup` 检查并发、异常退出和目录保留情况。
- 单独验证时使用 `deploy/with-build-temp.sh npm --prefix web run test:management` 或 `deploy/with-build-temp.sh go -C server test ./...`。仅用来验证的二进制文件、构建副本、截图和日志也放到子命令的 `$TMPDIR` 下，例如 `deploy/with-build-temp.sh bash -c 'go -C server build -o "$TMPDIR/vaultdash" .'`。
- 如遇强制终止，先确认目录归属及进程已退出，再清理本次任务的残留。保留线上文件、原始媒体、业务数据、配置、交付产物和必要的回滚备份。不要整目录清空共享临时区、Go 或 npm 缓存，也不要清理其他任务的文件。
