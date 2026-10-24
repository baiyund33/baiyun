#!/usr/bin/env python3
"""权限缓存对照/持续/有界Redis故障验收；真实执行必须显式确认。"""
import argparse
import datetime as dt
import getpass
import json
from pathlib import Path
import socket
import signal
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[2]
MAX_PLANNED_MESSAGES = 300000


def plan(source, mode, steady_rate=None, steady_seconds=None):
    if not isinstance(source, dict):
        raise ValueError('配置必须为JSON对象')
    def contains_secret(value):
        if isinstance(value, dict):
            return any('password' in str(k).lower() or 'token' in str(k).lower() or contains_secret(v)
                       for k, v in value.items())
        if isinstance(value, list):
            return any(contains_secret(v) for v in value)
        return False
    if contains_secret(source):
        raise ValueError('配置不可包含密码或令牌')
    if steady_rate is not None or steady_seconds is not None:
        if mode != 'steady':
            raise ValueError('--steady-rate和--steady-seconds仅用于steady模式')
    rate = 3000 if steady_rate is None else steady_rate
    seconds = 60 if steady_seconds is None else steady_seconds
    if isinstance(rate, bool) or not isinstance(rate, int) or not 1 <= rate <= 10000:
        raise ValueError('steady速率需1～10000条/秒')
    if isinstance(seconds, bool) or not isinstance(seconds, int) or not 1 <= seconds <= 600:
        raise ValueError('steady时长需1～600秒')
    if mode == 'steady' and rate * seconds > MAX_PLANNED_MESSAGES:
        raise ValueError('steady计划消息不能超过300000条')
    c = dict(source)
    presets = {
        'compare': [('burst', 6000, 30)],
        'steady': [('steady', rate, seconds)],
        'soak': [('soak', 300, 600)],
        'recovery': [('baseline', 200, 20), ('fault_window', 200, 20), ('recovery', 200, 30)],
    }
    c['phases'] = [dict(name=n, rate=r, seconds=s) for n, r, s in presets[mode]]
    c['auditPages'] = 100
    if c.get('users') != 500 or c.get('waitFor') != 'accepted' or c.get('maxInFlight') != 2000:
        raise ValueError('本验收要求原500账号、accepted、maxInFlight=2000配置')
    return c


def redis_command(port, password, parts, username=''):
    def send(stream, values):
        values = [str(v).encode('utf-8') for v in values]
        stream.write(b'*' + str(len(values)).encode() + b'\r\n')
        for value in values:
            stream.write(b'$' + str(len(value)).encode() + b'\r\n' + value + b'\r\n')
        stream.flush()
        # 只接受AUTH/PING/CLIENT PAUSE的简单成功回复；不暴露服务端错误原文。
        reply = stream.readline(4096)
        if reply not in (b'+OK\r\n', b'+PONG\r\n'):
            raise RuntimeError('Redis认证、权限或命令执行失败（原文不输出）')
    with socket.create_connection(('127.0.0.1', port), timeout=3) as conn:
        with conn.makefile('rwb') as stream:
            if password:
                send(stream, ['AUTH', username, password] if username else ['AUTH', password])
            send(stream, parts)


def parse_logs(text):
    rows = []
    for line in text.splitlines():
        try:
            rows.append(json.loads(line[line.index('{'):]))
        except (ValueError, TypeError):
            pass
    return rows


def evaluate(report, rows, mode, fault_end=None):
    stats = [r for r in rows if r.get('content') == 'chat_permission_cache_stats']
    diagnostics = [r for r in rows if r.get('content') == 'chat_permission_cache_diagnostics']
    totals = {k: sum(r.get(k, 0) for r in stats) for k in
              ('hits', 'dbLoads', 'cacheErrors', 'fallbacks', 'fenceRejected', 'uncertainWrites')}
    checks = {
        'messages_and_range_audit_passed': report.get('status') == 'passed',
        'cache_stats_present': bool(stats),
        'new_diagnostics_present': bool(diagnostics),
        'cache_hits_observed': totals['hits'] > 0,
        'no_unexpected_relation_write_outcome': totals['fenceRejected'] == totals['uncertainWrites'] == 0,
    }
    if mode != 'recovery':
        checks['no_cache_errors_or_fallbacks'] = totals['cacheErrors'] == totals['fallbacks'] == 0
    else:
        checks['fault_injected'] = fault_end is not None
        checks['fault_caused_fallback'] = totals['fallbacks'] > 0
        checks['circuit_recovered'] = any(r.get('recoveryDelta', 0) > 0 for r in diagnostics)
        late = []
        if fault_end:
            for r in stats:
                try:
                    when = dt.datetime.fromisoformat(r['@timestamp'].replace('Z', '+00:00'))
                    if when >= fault_end + dt.timedelta(seconds=10) and r.get('hits', 0) > 0:
                        late.append(r)
                except (KeyError, ValueError):
                    pass
        checks['healthy_after_recovery'] = bool(late) and all(
            r.get('cacheErrors', 0) == r.get('fallbacks', 0) == 0 for r in late)
    return {'mode': mode, 'checks': checks, 'cacheTotals': totals,
            'passed': all(checks.values())}


def collect(service, since, target):
    try:
        proc = subprocess.run(['docker', 'logs', '--since', since, service], capture_output=True, text=True, timeout=30)
    except (OSError, subprocess.TimeoutExpired):
        target.write_text('', encoding='utf-8')
        return False
    if proc.returncode:
        target.write_text('', encoding='utf-8')
        return False
    text = proc.stdout + '\n' + proc.stderr
    lines = [line for line in text.splitlines() if 'chat_diag_latency' in line or
             'chat_diag_pool' in line or 'chat_permission_cache_' in line]
    target.write_text('\n'.join(lines) + '\n', encoding='utf-8')
    return True


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--config', required=True, help='原500账号accepted/2000配置，不含密码')
    parser.add_argument('--mode', choices=['compare', 'steady', 'soak', 'recovery'], required=True)
    parser.add_argument('--steady-rate', type=int, help='仅steady：每秒速率1～10000，默认3000，总量最多300000条')
    parser.add_argument('--steady-seconds', type=int, help='仅steady：持续1～600秒，默认60，总量最多300000条')
    parser.add_argument('--dry-run', action='store_true')
    parser.add_argument('--confirm-write', action='store_true')
    parser.add_argument('--confirm-shared-redis-pause', action='store_true',
                        help='仅recovery：确认共享Redis全部命令暂停2000ms，自动到期，不重启或清数据')
    parser.add_argument('--redis-port', type=int, default=3333)
    parser.add_argument('--redis-user', default='')
    args = parser.parse_args(argv)
    try:
        c = plan(json.loads(Path(args.config).read_text(encoding='utf-8')), args.mode, args.steady_rate, args.steady_seconds)
    except (ValueError, OSError) as exc:
        parser.error(str(exc))
    if args.dry_run:
        print(json.dumps(c, ensure_ascii=False, indent=2))
        print('仅核对；recovery真实运行会暂停本机共享Redis全部命令2000ms。')
        return 0
    if not args.confirm_write:
        parser.error('真实写入需--confirm-write')
    if args.mode == 'recovery' and not args.confirm_shared_redis_pause:
        parser.error('共享Redis短暂停顿需--confirm-shared-redis-pause；请勿与其他压测叠加')
    if not 1 <= args.redis_port <= 65535:
        parser.error('Redis端口无效')
    redis_password = ''
    if args.mode == 'recovery':
        redis_password = getpass.getpass('Redis密码（仅内存使用，不写报告；无密码可回车）：')
        try:
            redis_command(args.redis_port, redis_password, ['PING'], args.redis_user)
        except (OSError, RuntimeError):
            parser.error('本机Redis认证/连接验证失败，未启动发压')
    started = dt.datetime.now(dt.timezone.utc).isoformat()
    folder = ROOT / 'tools/ws-loadtest/results' / ('permission-' + args.mode + '-' + dt.datetime.now(dt.timezone.utc).strftime('%Y%m%dT%H%M%S%fZ'))
    folder.mkdir(parents=True)
    config = folder / 'config.json'
    config.write_text(json.dumps(c, ensure_ascii=False, indent=2), encoding='utf-8')
    command = [sys.executable, '-u', str(ROOT / 'tools/ws-loadtest/server_burst.py'),
               '--config', str(config), '--confirm-write', '--observe', '--containers',
               'im-ws', 'social-rpc', 'user-rpc', 'mongodb', 'mysql', 'redis', 'kafka']
    report_folder, fault_end, fault_attempted, fault_error = None, None, False, False
    proc = subprocess.Popen(command, cwd=ROOT, stdout=subprocess.PIPE, text=True, encoding='utf-8')
    try:
        for line in proc.stdout:
            print(line, end='', flush=True)
            if line.startswith('报告目录:'):
                candidate = Path(line.split(':', 1)[1].strip()).resolve()
                if candidate.is_relative_to((ROOT / 'tools/ws-loadtest/results').resolve()):
                    report_folder = candidate
            if args.mode == 'recovery' and not fault_attempted and line.strip() == '阶段 fault_window':
                fault_attempted = True
                try:
                    redis_command(args.redis_port, redis_password, ['CLIENT', 'PAUSE', '2000', 'ALL'], args.redis_user)
                    fault_end = dt.datetime.now(dt.timezone.utc) + dt.timedelta(seconds=2)
                    print('已触发共享Redis暂停2000ms；Redis自动恢复，无需重启。', flush=True)
                except (OSError, RuntimeError):
                    fault_error = True
                    print('故障注入未获得成功确认，本轮不计故障验收通过。', flush=True)
        code = proc.wait()
    except BaseException:
        # 给原包装器机会将取消传给Go引擎并保存报告，避免直接留下发压子进程。
        if proc.poll() is None:
            proc.send_signal(signal.SIGINT)
        try:
            proc.wait(timeout=50)
        except subprocess.TimeoutExpired:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
        raise
    finally:
        proc.stdout.close()
        redis_password = ''
        # CLIENT PAUSE为服务端有界操作，控制进程退出也会自行到期。
    ws_ok = collect('im-ws', started, folder / 'ws.log')
    social_ok = collect('social-rpc', started, folder / 'social.log')
    report = {}
    if report_folder:
        try:
            report = json.loads((report_folder / 'report.json').read_text(encoding='utf-8'))
        except (OSError, ValueError):
            pass
    summary = evaluate(report, parse_logs((folder / 'social.log').read_text(encoding='utf-8')), args.mode, fault_end)
    summary['reportDirectory'] = str(report_folder) if report_folder else None
    summary['faultPauseMs'] = 2000 if fault_end else 0
    summary['checks'].update(logs_collected=ws_ok and social_ok, engine_exit_ok=code == 0,
                             fault_command_confirmed=not fault_error)
    summary['passed'] = all(summary['checks'].values())
    (folder / 'verification.json').write_text(json.dumps(summary, ensure_ascii=False, indent=2), encoding='utf-8')
    print('验收目录:', folder)
    print('验收结果:', 'passed' if summary['passed'] else 'failed')
    return 0 if summary['passed'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
