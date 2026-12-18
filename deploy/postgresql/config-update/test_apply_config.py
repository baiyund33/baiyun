import importlib.util, json, tempfile, unittest
from pathlib import Path
from unittest.mock import patch
spec=importlib.util.spec_from_file_location('update',Path(__file__).with_name('apply_config.py'))
u=importlib.util.module_from_spec(spec);spec.loader.exec_module(u)
S=json.loads(Path(__file__).with_name('settings.json').read_text())
BASE='''Name: example.rpc
Etcd:
  Hosts:
  - example:2379
# MySQL 配置
Mysql:
  DataSource: fake-old-secret
Redisx:
  Host: redis:6379
  Pass: fake-secret
ReadCache:
  Enabled: false
  Prefix: old
  TimeoutMs: 100
ProfileEvents:
  Enabled: true
'''
class ConfigTests(unittest.TestCase):
 def test_preserve_and_idempotent(self):
  out=u.transform(BASE,'social',S)
  for line in ['  Pass: fake-secret','  Enabled: false','  Enabled: true','  TimeoutMs: 100','  - example:2379']:
   self.assertIn(line,out)
  self.assertNotIn('Mysql:',out);self.assertNotIn('fake-old-secret',out)
  self.assertIn('  MaxOpenConns: 32',out)
  self.assertIn('baiyun:permission:pg:v1',out)
  self.assertEqual(out,u.transform(out,'social',S))
 def test_reject_ambiguous_yaml(self):
  for text in [BASE+'Redisx:\n  Host: other\n',BASE.replace('  Prefix: old','  Prefix: old\n  Prefix: other'),BASE.replace('ReadCache:','ReadCache: &alias')]:
   with self.assertRaises(ValueError):u.transform(text,'user',S)
 def make_root(self,root):
  compose=[];env=[]
  for scope in ('user','social'):
   key='BAIYUN_'+scope.upper()+'_POSTGRES_DSN'
   env.append(key+"=host=43.136.35.79 port=17890 dbname=bydatabase user=test password='fake value'")
   compose.append('  '+scope+'-rpc:\n    environment:\n      - '+key+'=${'+key+':-}\n')
   p=root/('apps/'+scope+'/rpc/etc/'+scope+'.yaml');p.parent.mkdir(parents=True);p.write_text(BASE,encoding='utf-8')
  (root/'.env').write_text('\n'.join(env));(root/'docker-compose.yml').write_text('services:\n'+''.join(compose))
 def test_preflight_and_backup(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);self.make_root(root);env=(root/'.env').read_bytes()
   planned=u.preflight(root,S)
   self.assertEqual(planned[0][1].read_text(encoding='utf-8'),BASE)
   backup=u.apply(planned,root/'backups')
   self.assertEqual((backup/'user.yaml').read_text(encoding='utf-8'),BASE)
   self.assertEqual((root/'.env').read_bytes(),env)
   self.assertIsNone(u.apply(u.preflight(root,S),root/'backups'))
 def test_preflight_missing_variable(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);self.make_root(root);(root/'.env').write_text('')
   with self.assertRaises(ValueError):u.preflight(root,S)
 def test_rollback(self):
  with tempfile.TemporaryDirectory() as d:
   root=Path(d);self.make_root(root);planned=u.preflight(root,S);real=u.atomic_write
   def writer(p,t):
    if p.name=='social.yaml':raise OSError('test failure')
    real(p,t)
   with patch.object(u,'atomic_write',side_effect=writer):
    with self.assertRaisesRegex(ValueError,'已恢复'):u.apply(planned,root/'backups')
   for row in planned:self.assertEqual(row[1].read_text(encoding='utf-8'),BASE)
 def test_refuse_live_containers(self):
  import subprocess
  for stdout in ['/user-rpc true\n/social-rpc false\n','/user-rpc false\n']:
   with patch.object(u.subprocess,'run',return_value=subprocess.CompletedProcess([],0,stdout,'')):
    with self.assertRaises(ValueError):u.require_stopped()
  with patch.object(u.subprocess,'run',return_value=subprocess.CompletedProcess([],0,'/user-rpc false\n/social-rpc false\n','')):u.require_stopped()
if __name__=='__main__':unittest.main()
