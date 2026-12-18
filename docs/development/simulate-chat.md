# 后台持续模拟聊天

## 启动和停止

用户要求脚本放/data/sh，后台不设总时长、用一个命令结束。当前入口tools/ws-loadtest/simulate-chat.sh，通过SIM_*顶部环境变量配置，公开start（默认）、stop、status、logs。将bin/baiyun-chat-sim-background-20261205.zip上传/data/sh后：

```bash
cd /data/sh
unzip -o baiyun-chat-sim-background-20261205.zip -d /data/sh
chmod +x simulate-chat.sh
bash -n simulate-chat.sh
./simulate-chat.sh start
./simulate-chat.sh status
./simulate-chat.sh logs
./simulate-chat.sh stop
```

start隐藏输入统一密码、后台自动构建和准备账号，不需nohup；关闭FinalShell继续运行。logs中Ctrl+C仅退出日志查看，stop请求后台向当前Go进程发送SIGINT（取消上下文、关闭连接并尝试写本轮报告），最多等待60秒，超时提示仍在收尾而不强杀。停止不代表Kafka已受理消息撤销，消费者仍可能完成保存。服务器重启后不自动恢复，不安装systemd。stop/status无需密码或Go环境。

## 常用配置

文件顶部SIM_PROJECT_DIR=/data/baiyun、SIM_USERS=100偶数、SIM_INTERVAL=1s、SIM_MODE=all、SIM_PREFIX=sim1205、账号清单路径、用户/社交API、WS/Origin、超时/排空时间、建连间隔、Go可执行文件。SIM_STATE_DIR默认/data/sh/chat-sim-state，控制命令必须使用同一状态目录。BAIYUN_LOADTEST_PASSWORD默认交互输入，不存文件、不写命令参数。

没有总运行时长。内部SIM_ROUND_DURATION默认3m只是统计分段：第一轮all自动注册/登录/建立双向好友，后续run复用清单；每轮结束保存独立报告、释放内存、重新登录建连，然后开始下一轮。分段之间有建连间隙，不是所有连接永不重建的长期连接测试。每个成功轮次持续运行，出错则退出并记录失败，不掩盖Bug或自动重发不确定消息。需要连续保持连接的耐久测试应单独扩展Go引擎。

同一账号清单再次启动必须使用同一密码；改前缀对应新批次。默认sim12050000和sim12050001为一对，可在停止后网页登录查看真实消息。消息为loadtest批次文本，不模拟自然语言、已读或历史翻页。工具通过真实公开API注册和建立好友，聊天入Mongo；用户及好友入当前RPC的PG；不直接造数据库或JWT。

```bash
# 临时提高负载；其余设置沿用
SIM_INTERVAL=100ms ./simulate-chat.sh start
```

目标速率约人数/间隔，实际受应答和排队限制。报告不是严格定速容量结论。工具校验每段最多100万计划消息；调大人数或缩短间隔时也要调小内部报告分段，以满足现有内存预算。

## 进程、日志和数据

Linux Bash及util-linux的flock/setsid、readlink、Go和项目源码为前置。start用flock持有状态目录锁，worker和子进程共享锁，阻止同目录新版本重复启动；setsid创建独立会话，终端断开不停止。worker.pid记录监督进程；stop先核对/proc命令行是本脚本worker，拒绝误杀其他PID。不删除锁文件，进程退出自动释放内核锁。锁只覆盖相同状态目录的新脚本实例，不管理旧nohup脚本或其他压测程序。

日志/data/sh/chat-sim-state/chat-sim.log追加保存；每轮报告默认/data/baiyun/tools/ws-loadtest/results/<批次>.json。临时二进制退出时清理，账号、好友和消息以及日志/报告不会自动清理；长期运行需关注磁盘容量。日志与状态文件默认权限受umask077限制。密码只在内存/子进程环境，不落配置。项目运行依赖见[后端部署](../deploy/backend-compose.md)、[PG迁移](../deploy/postgresql.md)。没有新建服务容器或改业务配置，不需要重部署。

另开终端观察CPU和内存（CPU上涨不等于出现Bug）：

```bash
docker stats im-ws im-rpc social-rpc user-rpc postgres mongodb kafka redis
```

## 文件和参考

Shell只组织生命周期，业务复用main.go execute、accounts.go prepare、load.go runLoad/sendMessages、metrics.go统计Kafka受理/保存确认/实收，独立报告保留失败证据。参考项目deploy/script/im-ws-dev.sh和apps/im/ws/im.go仅用于入口组织参考，本项目不复制其镜像、凭据或删除部署操作。

## 验证边界

2026-12-05：找到E:/git/Git/bin/bash.exe后，bash -n通过；status/stop在未运行时返回正常，未知命令返回1。此前全盘认定没有Git Bash不准确，已纠正。现有Go工具相关回归此前通过。Git Bash不含flock/setsid，不能替代Linux端后台锁、信号、轮换和真实HTTP/WS全流程验收。UTF8无BOM/LF和新包CRC检查通过。服务器需先执行bash -n，再小流量start/status/logs/stop验证；未发送远程负载，不声称CPU或业务已实测。
