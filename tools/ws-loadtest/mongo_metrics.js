// 只读采样；由已部署Mongo容器内的mongosh执行。不启用profiler、不更改参数、不输出凭据。
// 使用容器现有初始化账号环境；没有权限或环境变量时只输出固定错误。
const admin = db.getSiblingDB('admin');
try {
  const user = process.env.MONGO_INITDB_ROOT_USERNAME;
  const password = process.env.MONGO_INITDB_ROOT_PASSWORD;
  if (user && password) admin.auth(user, password);
  for (let i = 0; i < 600; i++) {
    const s = admin.runCommand({serverStatus: 1});
    if (!s.ok) throw new Error('unavailable');
    const cache = s.wiredTiger?.cache || {};
    print(JSON.stringify({at: new Date().toISOString(),
      opcounters: s.opcounters,
      writes: s.opLatencies?.writes,
      reads: s.opLatencies?.reads,
      connections: s.connections,
      globalLockQueue: s.globalLock?.currentQueue,
      wiredTiger: {cacheUsedBytes: cache['bytes currently in the cache'],
        cacheMaxBytes: cache['maximum bytes configured'], dirtyBytes: cache['tracked dirty bytes in the cache'],
        pagesRead: cache['pages read into cache'], pagesWritten: cache['pages written from cache']}
    }));
    sleep(2000);
  }
} catch (_) { print(JSON.stringify({at: new Date().toISOString(), error: 'mongo_metrics_unavailable_check_auth_and_permissions'})); quit(1); }
