# 服务器多账号HTTP压测脚本

用服务器本机Python登录多个已有账号，使用wrk轮询各自JWT查询API。无需前端、Go引擎或Python第三方包，不创建账号/好友/消息，不修改数据库。默认查询绕过公网、Nginx和TLS，保留API→RPC→Redis/MySQL。

默认配置：100账号，`wsbench0001`～`wsbench0100`，登录 `http://127.0.0.1:8888`，查询 `http://127.0.0.1:8889`，并发 `20,30,50`，2线程，每档120秒，超时5秒。账号必须已存在且使用相同密码。

## Ubuntu服务器执行

将此目录完整上传至 `/data/baiyun/tools/http-loadtest`，至少包含 `server_multi.py` 和 `multi-account.lua`。此前若已安装wrk/python3，无需重复安装；缺少时：

```bash
apt-get update
apt-get install -y python3 wrk
```

APT若被127.0.0.1代理阻塞，使用[性能复盘中的临时绕过命令](../../docs/development/http-performance-100-to-3000.md)，不修改永久代理。

先检查默认参数，不登录、不压测：

```bash
cd /data/baiyun
python3 tools/http-loadtest/server_multi.py --dry-run
```

正式执行，出现提示后输入统一密码（不显示输入内容）：

```bash
python3 tools/http-loadtest/server_multi.py
```

或明确指定变量：

```bash
python3 tools/http-loadtest/server_multi.py \
  --users 100 --prefix wsbench --first 1 \
  --levels 20,30,50 --threads 2 --duration 120 --timeout 5 \
  --login-api http://127.0.0.1:8888 \
  --api http://127.0.0.1:8889
```

这就是100账号、整档20/30/50总并发，**不是账号数乘以并发数**。不自动刷新已失效令牌。

复用已有WS账号JSON清单时，实际清单全部账号替代users/prefix/first生成范围：

```bash
python3 tools/http-loadtest/server_multi.py \
  --accounts tools/ws-loadtest/accounts.local.json \
  --levels 20,50 --duration 120
```

只读取字符串phone字段，也支持字符串数组；忽略原passwordEnv，密码仍统一输入。文件最多1MB，实际账号2～10000个，无重复、长度最多20字符。若测试1000账号：`--users 1000`，范围为0001～1000；若以前账号从0000创建，应明确传 `--first 0`，不要假定0100一定存在。

## 参数与范围

| 参数 | 含义/范围 |
| --- | --- |
| --users / --prefix / --first | 已有账号范围，数量2～10000，序号至少补齐4位 |
| --accounts | 可选WS JSON或字符串数组清单，替代自动生成范围 |
| --levels | 1～8档严格递增并发，每档1～10000 |
| --threads | wrk线程1～16，不能超过最小并发，默认2 |
| --duration | 每档1～3600秒，默认120；无独立请求数量上限 |
| --timeout | 登录/预检和wrk超时1～60秒，默认5 |
| --login-api | 用户登录API基地址，默认本机8888 |
| --api | 压测API基地址，默认本机8889；只填协议/主机/端口 |
| --path | 固定白名单只读路径，默认好友第一页 |
| --output | 报告根目录，默认工具目录下results |
| --dry-run | 只验证参数与清单，不需要wrk，不登录/发查询/保存报告 |

另外允许 `/api/social/groups?limit=20`、`/api/im/conversations?limit=20`。最近会话需将 `--api` 改为 `http://127.0.0.1:8891`，登录地址仍8888；不支持多账号固定好友历史目标。

## 执行流程与指标

1. 校验参数和账号，最多4路逐账号登录，确认用户ID互不重复；全部成功才继续，登录不计入查询QPS。
2. 只预检第一个账号一次查询，要求HTTP成功且JSON可解析；不自动预热全部账号。
3. 在权限受限临时目录保存令牌文件（目录通常0700、文件0600），给wrk读取；命令行和Lua源码不含令牌，密码不传给wrk子进程。
4. 每个线程按不同起点和线程数步长轮询身份，先构造请求再复用，汇总各线程账号覆盖。
5. 每档显示wrk吞吐/延迟和额外P95/P99、HTTP2xx/响应数、账号覆盖，保存分档JSON及summary.json。
6. 正常完成、异常或Ctrl+C结束时清理临时令牌；Ctrl+C可保留已完成档位。SIGKILL/机器故障无法保证执行清理，不在公共目录中手工保存令牌。

示例输出文件名（实际包含时间和随机后缀）：

```text
tools/http-loadtest/results/multi-<UTC时间>-<随机后缀>/
  concurrency-20.json
  concurrency-30.json
  concurrency-50.json
  summary.json
```

报告记录模式/账号数/接口/线程/时长、QPS、P95/P99、接收字节、HTTP状态分布、2xx数量/比例、连接/读/写/超时错误及已发起账号覆盖。账号值、密码、JWT、响应正文不保存。原始wrk输出在终端显示；若要保留，可手动使用tee，注意退出码判断。

`httpSuccessRate`分母是收到回调的HTTP响应数，不包括未收到HTTP响应的网络失败，因此必须同时看socketErrors。不要把错误数简单相加当失败请求数，某些wrk错误计数可能重叠。`accountsUsed`是发起覆盖，不是每个账号都成功。

状态completed仅表示所有档位结束且未观察到统计错误；有非2xx/网络错误或零响应时为completed_with_errors，退出码1。任一401使对应线程停止，本档其他线程不保证同刻停止；主程序读到401报告后停止后续档位并标failed。登录失败在压测开始前终止，不生成查询报告。

当前wrk阶段只统计HTTP状态，**不逐响应校验JSON或业务语义**；与前端Go工具的JSON校验口径不同。Lua response回调也有开销，不把结果与原单账号无回调wrk完全等同。同机工具占用服务器CPU，仍需另一终端执行 `docker stats social-api social-rpc user-rpc redis mysql` 并观察整机资源。

## 排错与凭据

- 默认交互输入密码，不把密码写进脚本或命令参数。非交互环境可预先安全注入BAIYUN_HTTP_PASSWORD；脚本不回显且不传给wrk，但当前终端环境仍由使用方管理。
- 第N个账号登录失败：核对账号范围和统一密码、用户API日志；错误不回显原响应。
- 连接失败：先核对8888/8889发布与服务就绪、`docker compose ps`，不是通过清空数据恢复。
- 缺少multi-account.lua：两文件必须同目录；无需chmod，直接python3运行。
- 只有全部账号都用过，不代表数据量相同；注明空好友账号比例和缓存冷热状态，再与单账号对照。

## 实测边界与代码验证

2026-10-21后续用户真实输出：默认100账号全部登录/覆盖，20/30/50并发各120秒，3071.72/3371.45/3768.76QPS，P95 12.27/16.45/24.07ms，P99 17.61/22.26/31.63ms，累计1225966响应全部HTTP2xx，输出无socket错误提示。报告在服务器results/multi-20261021T033225Z-syvnwaz5/summary.json，代理未读取原文件。以下“本次仅模拟”为开发时状态，最新实测详见[开发文档](../../docs/development/http-server-multi-loadtest.md)；仍不代表逐响应业务语义验证或全IM容量。

本次仅本地模拟验证，没有在服务器执行本脚本或发起新压测。Python标准库6项测试覆盖参数/清单、独立登录/去代理、失败/重复身份、脱敏/临时清理、401停止、dry-run；Go的GopherLua隔离测试执行真实Lua，验证2线程100账号及3线程5账号覆盖、401与JSON报告。服务器运行只需要Python3和wrk，不需要Go或这些测试依赖。

```text
python3 -m unittest discover -s tools/http-loadtest/tests -p 'test_*.py' -v
go test -mod=readonly ./tools/http-loadtest/tests -count=1 -timeout=30s
```

参考：已有多账号Go引擎与WS清单格式，[wrk官方参数](https://github.com/wg/wrk)、[Lua接口](https://github.com/wg/wrk/blob/master/SCRIPTING)。详细设计见[开发文档](../../docs/development/http-server-multi-loadtest.md)。
