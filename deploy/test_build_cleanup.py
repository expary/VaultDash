"""运行 make test-build-cleanup，独立验证构建临时目录与 Vite 缓存。"""

import os
from pathlib import Path
import signal
import subprocess
import tempfile
import unittest
import zipfile


ROOT = Path(__file__).resolve().parents[1]
WRAPPER = ROOT / 'deploy/with-build-temp.sh'


class BuildCleanupTest(unittest.TestCase):
    def setUp(self):
        sandbox = tempfile.TemporaryDirectory(prefix='vaultdash cleanup ')
        self.addCleanup(sandbox.cleanup)
        self.base = Path(sandbox.name).resolve()
        self.keep = self.base / 'keep'
        self.keep.write_text('preserve')
        self.env = dict(os.environ, TMPDIR=str(self.base), NODE_DISABLE_COMPILE_CACHE='1')

    def check_clean(self):
        self.assertEqual(list(self.base.iterdir()), [self.keep])
        self.assertEqual(self.keep.read_text(), 'preserve')

    def test_parallel_builds(self):
        # 保持首个任务运行，第二个任务失败退出时不能影响它。
        hold = 'touch "$TMPDIR/active"; echo "$TMPDIR"; read -r -t 10 done && test -f "$TMPDIR/active"'
        with subprocess.Popen([WRAPPER, 'bash', '-ec', hold], env=self.env,
                              stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True) as first:
            active = Path(first.stdout.readline().strip())
            self.assertEqual(active.parent, self.base)
            fail = '''test "$GOTMPDIR" = "$TMPDIR"
                      test "$TMPDIR" != "$1"
                      ln -s "$2" "$TMPDIR/link"
                      exit 37'''
            second = subprocess.run([WRAPPER, 'bash', '-ec', fail, 'test', active, self.keep],
                                    env=self.env, timeout=5)
            self.assertEqual(second.returncode, 37)
            self.assertEqual(set(self.base.iterdir()), {active, self.keep})
            first.communicate('done\n', timeout=5)
            self.assertEqual(first.returncode, 0)
        self.check_clean()

    def test_interrupted_build(self):
        result = subprocess.run([WRAPPER, 'bash', '-ec', 'touch "$TMPDIR/file"; kill -TERM "$PPID"'],
                                env=self.env, timeout=5)
        self.assertEqual(result.returncode, 128 + signal.SIGTERM)
        self.check_clean()

    def test_interrupt_reaches_build_process_group(self):
        # 只向包装器发信号。子命令及其正在运行的子进程都不应继续生成产物。
        build = "bash -c 'echo ready; sleep 0.5; echo finished'; echo published"
        for sig in (signal.SIGHUP, signal.SIGINT, signal.SIGTERM):
            with self.subTest(sig=sig), subprocess.Popen(
                    [WRAPPER, 'bash', '-ec', build], env=self.env,
                    stdout=subprocess.PIPE, text=True) as proc:
                self.assertEqual(proc.stdout.readline().strip(), 'ready')
                proc.send_signal(sig)
                output, _ = proc.communicate(timeout=5)
                self.assertEqual(proc.returncode, 128 + sig)
                self.assertEqual(output, '')
                self.check_clean()

    def test_plugin_archive(self):
        # 在临时项目里打包，保留旧任务目录并模拟压缩中途失败。
        project = self.base
        (project / 'deploy').mkdir()
        (project / 'deploy/with-build-temp.sh').symlink_to(WRAPPER)
        (project / '.plugin').mkdir()
        marker = project / '.plugin/keep'
        marker.write_text('preserve')
        for folder in ['server/plugin/demo', 'web/src/plugin/demo']:
            source = project / folder
            source.mkdir(parents=True)
            (source / 'example').write_text(folder)

        command = ['make', '-f', ROOT / 'Makefile', 'plugin', 'PLUGIN=demo']
        archive = project / 'demo.zip'
        expected = set(project.iterdir()) | {archive}
        subprocess.run(command, env=self.env, cwd=project, capture_output=True, timeout=10, check=True)
        self.assertEqual(set(project.iterdir()), expected)
        with zipfile.ZipFile(archive) as package:
            self.assertEqual(package.read('demo/server/plugin/demo/example'), b'server/plugin/demo')
            self.assertEqual(package.read('demo/web/plugin/demo/example'), b'web/src/plugin/demo')

        original = archive.read_bytes()
        broken_zip = project / 'deploy/zip'
        broken_zip.write_text('#!/bin/sh\necho partial > "$2"\nexit 42\n')
        broken_zip.chmod(0o755)
        env = dict(self.env, PATH=str(broken_zip.parent) + os.pathsep + self.env['PATH'])
        failed = subprocess.run(command, env=env, cwd=project, capture_output=True, timeout=10)
        self.assertNotEqual(failed.returncode, 0)
        self.assertEqual(archive.read_bytes(), original)
        self.assertEqual(marker.read_text(), 'preserve')
        self.assertEqual(set(project.iterdir()), expected)

    def test_vite_cache(self):
        script = """
            import { createTempCache } from './web/vitePlugin/tempCache.js'
            import { writeFileSync } from 'node:fs'
            const dir = createTempCache()
            writeFileSync(dir + '/file', 'test')
            console.log(dir)
        """
        for action, status in [('process.exitCode = 0', 0), ('process.exitCode = 37', 37),
                               ("process.kill(process.pid, 'SIGINT'); setTimeout(() => {}, 2000)", -signal.SIGINT)]:
            with self.subTest(action=action):
                result = subprocess.run(['node', '--input-type=module', '-e', script + action],
                                        cwd=ROOT, env=self.env, text=True, stdout=subprocess.PIPE, timeout=5)
                self.assertEqual(result.returncode, status)
                self.assertEqual(Path(result.stdout.strip()).parent, self.base)
                self.check_clean()


if __name__ == '__main__':
    unittest.main()
