import contextlib
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import threading
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('server_burst', Path(__file__).with_name('server_burst.py'))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ServerBurstTests(unittest.TestCase):
    def test_dry_run_never_spawns_or_asks_for_password(self):
        with patch.object(module.subprocess, 'Popen', side_effect=AssertionError('must not spawn')), \
             patch.object(module.getpass, 'getpass', side_effect=AssertionError('must not ask')), \
             contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(module.main(['--dry-run']), 0)

    def test_rejects_secret_configuration(self):
        with tempfile.TemporaryDirectory() as temp:
            file = Path(temp) / 'config.json'
            file.write_text(json.dumps({'password': 'must-not-be-printed'}), encoding='utf-8')
            output = io.StringIO()
            with contextlib.redirect_stderr(output), self.assertRaises(SystemExit):
                module.main(['--config', str(file), '--dry-run'])
            self.assertNotIn('must-not-be-printed', output.getvalue())

    def test_requires_explicit_write_flag(self):
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
            module.main([])

    def test_kafka_dry_run_reports_mode_and_never_sends(self):
        with patch.object(module.subprocess, 'Popen', side_effect=AssertionError('must not spawn')), \
             patch.object(module.getpass, 'getpass', side_effect=AssertionError('must not ask')), \
             contextlib.redirect_stdout(io.StringIO()) as output:
            self.assertEqual(module.main(['--config', str(Path(__file__).with_name('burst.kafka.example.json')), '--dry-run']), 0)
            self.assertIn('accepted', output.getvalue())
            self.assertIn('2000', output.getvalue())
            self.assertIn('106000', output.getvalue())

    def test_rejects_invalid_wait_or_unbounded_inflight(self):
        for change in [{'waitFor': 'anything'}, {'maxInFlight': 20001}, {'maxInFlight': -1}, {'maxInFlight': True}]:
            with tempfile.TemporaryDirectory() as temp:
                config = {'users': 2, 'phases': [{'rate': 1, 'seconds': 1}], **change}
                file = Path(temp) / 'config.json'
                file.write_text(json.dumps(config), encoding='utf-8')
                with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                    module.main(['--config', str(file), '--dry-run'])

    def test_resource_capture_is_read_only_and_sanitized(self):
        stop = threading.Event()
        class Result:
            returncode = 0
            stdout = '{"Name":"im-ws","CPUPerc":"2%"}\n'
        def run(command, **kwargs):
            self.assertEqual(command[:3], ['docker', 'stats', '--no-stream'])
            self.assertNotIn('shell', kwargs)
            stop.set()
            return Result()
        with tempfile.TemporaryDirectory() as temp, patch.object(module.subprocess, 'run', side_effect=run):
            file = Path(temp) / 'resources.jsonl'
            module.observe(stop, file, ['im-ws'])
            value = json.loads(file.read_text(encoding='utf-8'))
            self.assertEqual(value['containers'][0]['Name'], 'im-ws')


    def test_exports_generator_only_numeric_diagnostics_fields(self):
        with tempfile.TemporaryDirectory() as temp:
            folder = Path(temp)
            (folder / 'report.json').write_text(json.dumps({'generator': [{'phase': 'burst', 'cpuPercent': 12, 'snapshotMs': 0.1, 'password': 'not-exported'}]}), encoding='utf-8')
            module.export_generator(folder)
            row = json.loads((folder / 'generator.jsonl').read_text(encoding='utf-8'))
            self.assertEqual(row['cpuPercent'], 12)
            self.assertNotIn('password', row)


if __name__ == '__main__':
    unittest.main()
