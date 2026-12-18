import contextlib
import datetime as dt
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch, MagicMock

spec = importlib.util.spec_from_file_location('permission_verify', Path(__file__).with_name('permission_verify.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class PermissionVerificationTests(unittest.TestCase):
    def config(self):
        return {'users': 500, 'waitFor': 'accepted', 'maxInFlight': 2000,
                'ensureFriends': False, 'phases': [{'name': 'old', 'rate': 10, 'seconds': 10}]}

    def test_presets_stay_within_engine_budget_and_keep_original(self):
        source = self.config()
        for mode, planned in [('compare', 180000), ('steady', 180000), ('soak', 180000), ('recovery', 14000)]:
            c = module.plan(source, mode)
            self.assertEqual(sum(p['rate'] * p['seconds'] for p in c['phases']), planned)
            self.assertLessEqual(sum(p['seconds'] for p in c['phases']), 1200)
            self.assertLessEqual(max(p['seconds'] for p in c['phases']), 600)
            self.assertEqual(c['auditPages'], 100)
            self.assertFalse(c['ensureFriends'])
        self.assertEqual(source['phases'][0]['name'], 'old')

    def test_dry_run_never_spawns_or_asks_password(self):
        with tempfile.TemporaryDirectory() as temp:
            config = Path(temp) / 'config.json'
            config.write_text(json.dumps(self.config()), encoding='utf-8')
            with patch.object(module.subprocess, 'Popen', side_effect=AssertionError('spawn')), \
                 patch.object(module.getpass, 'getpass', side_effect=AssertionError('password')), \
                 contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(module.main(['--config', str(config), '--mode', 'recovery', '--dry-run']), 0)

    def test_custom_steady_rate_changes_only_rate_and_keeps_budget(self):
        source = self.config()
        c = module.plan(source, 'steady', 2500)
        self.assertEqual(c['phases'], [{'name': 'steady', 'rate': 2500, 'seconds': 60}])
        self.assertEqual(c['users'], 500)
        self.assertEqual(c['maxInFlight'], 2000)
        self.assertEqual(c['waitFor'], 'accepted')
        self.assertEqual(c['auditPages'], 100)
        self.assertEqual(source['phases'][0]['rate'], 10)
        for rate in [0, -1, 5001, 10001, True, 2500.5]:
            with self.assertRaises(ValueError):
                module.plan(source, 'steady', rate)
        for mode in ['compare', 'soak', 'recovery']:
            with self.assertRaises(ValueError):
                module.plan(source, mode, 2500)

    def test_3000_for_100_seconds_and_bounded_custom_duration(self):
        source = self.config()
        c = module.plan(source, 'steady', 3000, 100)
        self.assertEqual(c['phases'], [{'name': 'steady', 'rate': 3000, 'seconds': 100}])
        self.assertEqual(c['users'], 500)
        self.assertEqual(c['maxInFlight'], 2000)
        self.assertEqual(module.plan(source, 'steady', 5000)['phases'][0]['seconds'], 60)
        for seconds in [0, -1, 601, True, 100.5]:
            with self.assertRaises(ValueError):
                module.plan(source, 'steady', 3000, seconds)
        for rate, seconds in [(3000, 101), (10000, 31), (501, 600)]:
            with self.assertRaises(ValueError):
                module.plan(source, 'steady', rate, seconds)
        for mode in ['compare', 'soak', 'recovery']:
            with self.assertRaises(ValueError):
                module.plan(source, mode, steady_seconds=100)

    def test_cli_300000_dry_run_never_starts_generator(self):
        with tempfile.TemporaryDirectory() as temp:
            config = Path(temp) / 'config.json'
            config.write_text(json.dumps(self.config()), encoding='utf-8')
            output = io.StringIO()
            with patch.object(module.subprocess, 'Popen', side_effect=AssertionError('spawn')), \
                 patch.object(module.getpass, 'getpass', side_effect=AssertionError('password')), \
                 contextlib.redirect_stdout(output):
                self.assertEqual(module.main(['--config', str(config), '--mode', 'steady', '--steady-rate',
                                              '3000', '--steady-seconds', '100', '--dry-run']), 0)
            parsed, _ = json.JSONDecoder().raw_decode(output.getvalue())
            self.assertEqual(parsed['phases'], [{'name': 'steady', 'rate': 3000, 'seconds': 100}])

    def test_custom_steady_cli_dry_run_outputs_150000_without_execution(self):
        with tempfile.TemporaryDirectory() as temp:
            config = Path(temp) / 'config.json'
            config.write_text(json.dumps(self.config()), encoding='utf-8')
            output = io.StringIO()
            with patch.object(module.subprocess, 'Popen', side_effect=AssertionError('spawn')), \
                 patch.object(module.getpass, 'getpass', side_effect=AssertionError('password')), \
                 contextlib.redirect_stdout(output):
                result = module.main(['--config', str(config), '--mode', 'steady', '--steady-rate', '2500', '--dry-run'])
            self.assertEqual(result, 0)
            parsed, _ = json.JSONDecoder().raw_decode(output.getvalue())
            self.assertEqual(parsed['phases'][0]['rate'] * parsed['phases'][0]['seconds'], 150000)

    def test_recovery_requires_separate_shared_redis_flag_before_any_action(self):
        with tempfile.TemporaryDirectory() as temp:
            config = Path(temp) / 'config.json'
            config.write_text(json.dumps(self.config()), encoding='utf-8')
            with patch.object(module.subprocess, 'Popen', side_effect=AssertionError('spawn')), \
                 patch.object(module.getpass, 'getpass', side_effect=AssertionError('password')), \
                 contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                module.main(['--config', str(config), '--mode', 'recovery', '--confirm-write'])

    def test_failed_engine_or_missing_diagnostics_cannot_pass(self):
        rows = [{'content': 'chat_permission_cache_stats', 'hits': 10}]
        self.assertFalse(module.evaluate({'status': 'passed'}, rows, 'steady')['passed'])

        rows.append({'content': 'chat_permission_cache_diagnostics'})
        self.assertTrue(module.evaluate({'status': 'passed'}, rows, 'steady')['passed'])
        self.assertFalse(module.evaluate({'status': 'failed'}, rows, 'steady')['passed'])
        rows[0]['fallbacks'] = 1
        self.assertFalse(module.evaluate({'status': 'passed'}, rows, 'steady')['passed'])

    def test_nested_secret_and_invalid_root_rejected(self):
        for source in [[], {**self.config(), 'nested': [{'password': 'hidden'}]}]:
            with self.assertRaises(ValueError):
                module.plan(source, 'steady')

    def test_recovery_requires_observed_fault_and_later_healthy_hits(self):
        end = dt.datetime(2026, 10, 22, tzinfo=dt.timezone.utc)
        rows = [
            {'content': 'chat_permission_cache_stats', 'hits': 5, 'fallbacks': 100, 'cacheErrors': 8,
             '@timestamp': end.isoformat()},
            {'content': 'chat_permission_cache_stats', 'hits': 100,
             '@timestamp': (end + dt.timedelta(seconds=20)).isoformat()},
            {'content': 'chat_permission_cache_diagnostics', 'recoveryDelta': 1},
        ]
        self.assertTrue(module.evaluate({'status': 'passed'}, rows, 'recovery', end)['passed'])
        self.assertFalse(module.evaluate({'status': 'passed'}, rows, 'recovery')['passed'])
        rows[1]['fallbacks'] = 1
        self.assertFalse(module.evaluate({'status': 'passed'}, rows, 'recovery', end)['passed'])

    def test_redis_command_uses_auth_and_bounded_pause_without_subprocess_secrets(self):
        stream = MagicMock()
        stream.readline.side_effect = [b'+OK\r\n', b'+OK\r\n']
        stream.__enter__.return_value = stream
        conn = MagicMock()
        conn.makefile.return_value = stream
        conn.__enter__.return_value = conn
        with patch.object(module.socket, 'create_connection', return_value=conn) as connect:
            module.redis_command(3333, 'test-secret', ['CLIENT', 'PAUSE', '2000', 'ALL'])
            connect.assert_called_once_with(('127.0.0.1', 3333), timeout=3)
        sent = b''.join(call.args[0] for call in stream.write.call_args_list)
        self.assertIn(b'AUTH', sent)
        self.assertIn(b'PAUSE', sent)
        self.assertIn(b'2000', sent)
        stream.readline.side_effect = [b'-WRONGPASS test-secret\r\n']
        with patch.object(module.socket, 'create_connection', return_value=conn), self.assertRaises(RuntimeError) as error:
            module.redis_command(3333, 'test-secret', ['PING'])
        self.assertNotIn('test-secret', str(error.exception))

    def test_collect_failure_is_recorded_without_fabricated_logs(self):
        with tempfile.TemporaryDirectory() as temp:
            target = Path(temp) / 'social.log'
            with patch.object(module.subprocess, 'run', side_effect=OSError('missing docker')):
                self.assertFalse(module.collect('social-rpc', 'now', target))
            self.assertEqual(target.read_text(encoding='utf-8'), '')

    def test_full_wrapper_injects_once_and_archives_verdict_without_password(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            config = root / 'config.json'
            config.write_text(json.dumps(self.config()), encoding='utf-8')
            report_folder = root / 'tools/ws-loadtest/results/server-burst-mock'
            report_folder.mkdir(parents=True)
            (report_folder / 'report.json').write_text('{"status":"passed"}', encoding='utf-8')
            proc = MagicMock()
            proc.stdout = io.StringIO('阶段 fault_window\n阶段 fault_window\n报告目录: ' + str(report_folder) + '\n')
            proc.wait.return_value = 0

            def collect(service, since, target):
                rows = [
                    {'content': 'chat_permission_cache_stats', 'hits': 10, 'fallbacks': 50},
                    {'content': 'chat_permission_cache_stats', 'hits': 100,
                     '@timestamp': (dt.datetime.now(dt.timezone.utc) + dt.timedelta(minutes=1)).isoformat()},
                    {'content': 'chat_permission_cache_diagnostics', 'recoveryDelta': 1},
                ]
                target.write_text('\n'.join(json.dumps(r) for r in rows), encoding='utf-8')
                return True

            with patch.object(module, 'ROOT', root), patch.object(module, 'collect', side_effect=collect), \
                 patch.object(module.subprocess, 'Popen', return_value=proc), \
                 patch.object(module.getpass, 'getpass', return_value='private-test-password'), \
                 patch.object(module, 'redis_command') as redis, contextlib.redirect_stdout(io.StringIO()):
                result = module.main(['--config', str(config), '--mode', 'recovery', '--confirm-write',
                                      '--confirm-shared-redis-pause'])
            self.assertEqual(result, 0)
            self.assertEqual(redis.call_count, 2)  # 一次PING预检，一次PAUSE，重复阶段通知不重复注入。
            self.assertEqual(redis.call_args_list[1].args[2], ['CLIENT', 'PAUSE', '2000', 'ALL'])
            verdict = next(root.glob('tools/ws-loadtest/results/permission-*/verification.json'))
            self.assertTrue(json.loads(verdict.read_text(encoding='utf-8'))['passed'])
            for path in root.rglob('*.json'):
                self.assertNotIn('private-test-password', path.read_text(encoding='utf-8'))


if __name__ == '__main__':
    unittest.main()
