# 服务器多账号直连API压测

日期：2026-10-21。代码及本机模拟检查完成，用户已提供服务器真实执行输出，见下表；此前公网100账号971.53QPS、本机单账号3120.59QPS仍是不同测试边界，不与本轮混算。

## 服务器真实结果（用户提供）

100个账号全部登录及首账号预检成功，默认本机8889好友列表、2线程、每档120秒：

| 总并发 | 完成/HTTP2xx | QPS | P95 | P99 | 身份覆盖 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 20 | 368778 / 368778 | 3071.72 | 12.27ms | 17.61ms | 100 |
| 30 | 404836 / 404836 | 3371.45 | 16.45ms | 22.26ms | 100 |
| 50 | 452352 / 452352 | 3768.76 | 24.07ms | 31.63ms | 100 |

三档共1225966次HTTP响应，全部2xx，贴出的wrk输出无连接/读写/超时错误提示。证据来自用户终端，不是代理代跑；最高是已观察能力，不是容量极限或长期稳定承诺。wrk不逐响应检查JSON/业务内容，账号好友量及缓存命中率、各档服务器资源明细仍未提供。

用户报告路径：`/data/baiyun/tools/http-loadtest/results/multi-20261021T033225Z-syvnwaz5/summary.json`，本地未读取该报告；UTC时间对应2026-10-21 11:32:25 Asia/Shanghai开始的报告目录标识。

## 功能目标与参考

把多账号均匀轮询查询搬到服务器本机执行，不依赖前端控制引擎，分离公网入口与后端处理能力。复用现有[多账号工具](http-multi-account-loadtest.md)的独立JWT/登录校验/总并发规则，沿用此前服务器wrk对照的线程与时长参数。

参考项目 `easy-im-master/go-im/apps/social/rpc/internal/logic/friendlistlogic.go` 已在前轮核对，提供好友业务查询背景，没有服务器多账号压测脚本。当前使用Python标准库+wrk，不创建另一套业务服务，不改goctl流程和正式协议；不新增服务器中间件。

## 文件、职责和流程

| 文件 | 职责 |
| --- | --- |
| [server_multi.py](../../tools/http-loadtest/server_multi.py) | 参数/清单、交互密码、最多4路登录、首账号预检、wrk逐档调度、临时凭据清理、汇总报告 |
| [multi-account.lua](../../tools/http-loadtest/multi-account.lua) | wrk各线程独立请求池、轮询身份、HTTP状态、覆盖与P95/P99/分档报告 |
| [工具README](../../tools/http-loadtest/README.md) | 可复制服务器命令、参数、报告解释与排错 |
| [Python测试](../../tools/http-loadtest/tests/test_server_multi.py) | 模拟HTTP/登录/报告及生命周期，不执行真实wrk负载 |
| [Lua测试](../../tools/http-loadtest/tests/lua_test.go) | GopherLua执行实际脚本，模拟wrk线程接口验证覆盖与401/统计 |

```text
Python参数校验 → 生成0001～0100或读取已有清单
  → 独立账号登录，禁止重复用户ID → 首账号查询JSON预检
  → 私有临时token文件 → wrk每档运行Lua
      → 各线程不同起点，按线程数量步长轮询
      → HTTP请求携带各自Authorization
      → 响应状态与账号覆盖，done输出分档JSON
  → Python保存summary，401终止后续档位
  → 正常/异常/中断清理临时文件
```

例如2线程100账号：线程0使用索引0、2、4…，线程1使用1、3、5…，共同覆盖整个池；不是两个线程都永远只测第一个账号。没有对每个账号额外创建并发任务，所以100账号和50连接仍是整档50连接。

## 默认运行（Ubuntu）

上传完整工具目录至 `/data/baiyun/tools/http-loadtest`，已有Python3/wrk即可：

```bash
cd /data/baiyun
python3 tools/http-loadtest/server_multi.py --dry-run
python3 tools/http-loadtest/server_multi.py \
  --users 100 --prefix wsbench --first 1 \
  --levels 20,30,50 --threads 2 --duration 120 --timeout 5
```

密码提示时输入统一密码。账号需已存在，不注册/建好友。默认登录本机8888、好友GET本机8889，不经公网/Nginx/TLS；保留API→RPC→Redis/MySQL。参数与APT代理排错见工具README，不修改正式配置或重启业务。

生成范围只是账号名称，不是新建业务账号；不同范围需调整first/prefix/users，或导入WS JSON。默认库仍有几人时不能假装100个账号存在。密码和JWT不写报告/命令参数，临时token文件只供当前任务使用，服务器结束后无需保留。

## 报告和错误处理

报告目录在工具results下，时间为UTC，分档concurrency-N.json加summary.json。结构含settings、status、results；每档含qps/p95Ms/p99Ms、completed/httpResponses/succeeded2xx/non2xx、httpSuccessRate、accountsUsed、socketErrors及HTTP状态分布。没有账号数组或响应正文。

Login失败或返回重复ID时，不执行wrk；一账号HTTP/JSON预检失败同样停止。401使当前wrk线程停止，其他线程并非可靠同步停止，Python收到结果后不再运行下一档。Ctrl+C保留已完成档位，未完成档位可能无报告。正常走完仍需检查socketErrors和non2xx，存在错误或零HTTP响应会标completed_with_errors并返回1，不能把高错误吞吐当业务成功。

Python请求禁用系统代理并拒绝重定向，API URL禁止嵌入账号密码；wrk子进程不继承密码变量与代理变量。Python的HTTPS预检使用默认证书验证，wrk阶段TLS行为由实际安装版本决定，不能把Python预检等同wrk逐请求认证；默认本机HTTP对照不涉及证书。原始服务错误响应不打印，不靠暴露敏感内容诊断。

## 验证状态

已执行Python6项模拟测试；Go真实Lua执行测试含100账号/2线程、5账号/3线程两个场景，验证覆盖、状态汇总、401和微秒转毫秒。脚本dry-run、Python语法与目标diff检查通过。后续用户已提供Linux真实wrk执行结果（见上表），代理未远程操作或读取服务器summary.json，长期容量/正确性仍需进一步验收。

本机测试使用现有依赖GopherLua，仅测试需要Go，服务器脚本运行不需要。未修改前端或现有Go引擎，无需重新打包业务或重启19090工具。

## 学习要点与限制

- 线程不是业务账号，连接数不是QPS；独立token才代表独立登录身份。
- 只预检一个账号，不能声称全池冷缓存或热缓存；多个档位会逐步预热Redis。
- Lua运行中只检查HTTP状态，预检才解析JSON；与Go工具逐响应JSON校验口径不同。
- HTTP成功率以收到的HTTP响应为分母，连接失败需另看socketErrors；不直接把各错误计数相加。
- 同机压测会与业务争用CPU，且绕过公网/Nginx/TLS；与公网971.53QPS的差异不是单一组件收益。
- 没有多账号数据量校验、按流行度权重、自动注册、单聊历史多目标或固定到达率；当前用于同条件逐档对照。

配套：[性能复盘](http-performance-100-to-3000.md) · [多账号前端](http-multi-account-loadtest.md) · [七服务部署](../deploy/backend-compose.md)。
