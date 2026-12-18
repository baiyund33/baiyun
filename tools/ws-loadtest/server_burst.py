#!/usr/bin/env python3
"""在仓库根运行。密码只传入子进程环境；不使用shell、不输出服务日志或凭据。"""
import argparse
import datetime
import getpass
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import threading
import time

ROOT = Path(__file__).resolve().parents[2]


def observe(stop, path, names):
    with path.open('w', encoding='utf-8') as output:
        while not stop.is_set():
            sample = {'at': datetime.datetime.now(datetime.timezone.utc).isoformat()}
            try:
                result = subprocess.run(['docker', 'stats', '--no-stream', '--format', '{{json .}}', *names],
                                        capture_output=True, text=True, timeout=8)
                if result.returncode == 0:
                    sample['containers'] = [json.loads(line) for line in result.stdout.splitlines() if line.strip()]
                else:
                    sample['error'] = 'docker_stats_failed'
            except (OSError, subprocess.TimeoutExpired, ValueError):
                sample['error'] = 'docker_stats_unavailable'
            try:
                sample['loadavg'] = Path('/proc/loadavg').read_text().strip()
                memory = Path('/proc/meminfo').read_text().splitlines()
                sample['memory'] = [line for line in memory if line.split(':')[0] in ('MemTotal', 'MemAvailable', 'SwapFree')]
            except OSError:
                pass
            output.write(json.dumps(sample, ensure_ascii=False) + '\n')
            output.flush()
            stop.wait(2)


GENERATOR_FIELDS = {'at', 'phase', 'cpuPercent', 'cpuSeconds', 'rssBytes', 'heapBytes', 'totalAllocatedBytes', 'goroutines', 'gcCycles', 'gcCpuSeconds', 'gcPauseCpuSeconds', 'snapshotMs'}

def export_generator(folder):
    try:
        report = json.loads((folder / 'report.json').read_text(encoding='utf-8'))
        with (folder / 'generator.jsonl').open('w', encoding='utf-8') as output:
            for sample in report.get('generator', []):
                output.write(json.dumps({k: v for k, v in sample.items() if k in GENERATOR_FIELDS}, ensure_ascii=False) + '\n')
    except (OSError, ValueError, TypeError, AttributeError):
        print('发压开销导出未完成；请保留report.json检查工具版本和报告状态。')


def main(argv=None):
    parser = argparse.ArgumentParser(description='消息突发/恢复/持续负载压测，真实写入Mongo消息')
    parser.add_argument('--config', default=str(ROOT / 'tools/ws-loadtest/burst.example.json'))
    parser.add_argument('--engine', help='已构建的ws-loadtest可执行文件；不填则用Go构建到临时目录')
    parser.add_argument('--confirm-write', action='store_true', help='确认真实写入测试消息')
    parser.add_argument('--observe', action='store_true', help='采集本机容器资源，公网远程运行时不代表目标服务器')
    parser.add_argument('--containers', nargs='+', default=['im-ws', 'social-rpc', 'user-rpc', 'mongodb', 'mysql', 'redis'])
    parser.add_argument('--dry-run', action='store_true', help='只核对配置与执行命令，不登录或发送消息')
    args = parser.parse_args(argv)
    config = Path(args.config).resolve()
    data = json.loads(config.read_text(encoding='utf-8'))
    if any('password' in key.lower() or 'token' in key.lower() for key in data):
        parser.error('配置不得包含密码或令牌')
    print('账号数:', data.get('users'), '；计划消息:', sum(p['rate'] * p['seconds'] for p in data['phases']))
    wait_for = data.get('waitFor', 'stored')
    limit = data.get('maxInFlight', 0) or data.get('users')
    if wait_for not in ('stored', 'accepted'):
        parser.error('waitFor只能为stored或accepted')
    if not isinstance(limit, int) or isinstance(limit, bool) or not 1 <= limit <= 20000:
        parser.error('全局在途上限需1～20000；配置0沿用账号数')
    print('等待模式:', wait_for, '；全局在途上限:', limit, '；受理不等于保存，未知结果不自动重试')
    if args.dry_run:
        print('仅核对；Go引擎会再次校验参数、账号、好友及协议。')
        return 0
    if not args.confirm_write:
        parser.error('请使用--confirm-write确认将真实保存测试消息')
    password = getpass.getpass('请输入测试账号统一密码：')
    if not password:
        parser.error('密码不能为空')
    batch = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')
    folder = ROOT / 'tools/ws-loadtest/results' / ('server-burst-' + batch + '-' + os.urandom(3).hex())
    folder.mkdir(parents=True, mode=0o700)
    stop = threading.Event()
    monitor = None
    with tempfile.TemporaryDirectory(prefix='baiyun-burst-') as temp:
        engine = args.engine
        if engine:
            engine = str(Path(engine).resolve())
        else:
            go = shutil.which('go')
            if not go:
                parser.error('需要Go工具链，或通过--engine指定预编译文件')
            engine = str(Path(temp) / ('ws-loadtest.exe' if os.name == 'nt' else 'ws-loadtest'))
            subprocess.run([go, 'build', '-mod=readonly', '-o', engine, './tools/ws-loadtest'], cwd=ROOT, check=True)
        environment = os.environ.copy()
        environment['BAIYUN_LOADTEST_PASSWORD'] = password
        for name in list(environment):
            if name.lower() in ('http_proxy', 'https_proxy', 'all_proxy'):
                environment.pop(name)
        password = ''
        command = [engine, '-mode', 'burst', '-burst-config', str(config), '-confirm-write', '-report', str(folder / 'report.json')]
        if args.observe:
            monitor = threading.Thread(target=observe, args=(stop, folder / 'resources.jsonl', args.containers), daemon=True)
            monitor.start()
        try:
            process = subprocess.Popen(command, cwd=ROOT, env=environment)
            environment.pop('BAIYUN_LOADTEST_PASSWORD', None)
            try:
                code = process.wait()
            except KeyboardInterrupt:
                # Unix终端也会给子进程SIGINT；显式发送保证非交互启动时同样取消。
                import signal
                if process.poll() is None:
                    try:
                        process.send_signal(signal.SIGINT)
                    except ProcessLookupError:
                        pass
                try:
                    code = process.wait(timeout=40)
                except subprocess.TimeoutExpired:
                    process.terminate()
                    code = process.wait(timeout=10)
        finally:
            environment.pop('BAIYUN_LOADTEST_PASSWORD', None)
            stop.set()
            if monitor:
                monitor.join(timeout=10)
    export_generator(folder)
    print('报告目录:', folder)
    return code


if __name__ == '__main__':
    sys.exit(main())
