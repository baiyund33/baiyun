# 阶段5：前端、运行和验收

## 前端从哪里开始看

| 文件 | 职责 |
| --- | --- |
| `web/src/components/DesktopWorkspace.tsx` | 主导航新增“群”，私聊列表明确忽略群WS消息 |
| `web/src/components/GroupWorkspace.tsx` | 群列表分页、创建/好友选择、成员展示、邀请、退出/解散确认 |
| `web/src/api/groups.ts` | JWT群管理请求，不传操作者ID |
| `web/src/hooks/useChat.ts` | 同一连接区分私聊与群消息，发送确认还检查群ID，防止相同正文串到其他目标 |
| `web/src/lib/chatEnvelope.ts` | 识别group_chat/群目标和chat/私聊目标 |
| `web/src/components/ChatPanel.tsx` | 复用消息面板与向上分页，群消息显示实际发送者昵称 |
| `web/src/hooks/useChatHistory.ts` | 根据groupId选择群历史或私聊历史接口 |
| `web/src/lib/historyPage.ts` | 分页游标及消息归属校验 |

成员快照每10秒在可见页面同步；也可重新打开群或点重试。群列表进入群模块时查询，受邀用户点击“同步群列表”可看到新加入的群。没有新增后台群通知事件或群未读徽标。

## 群聊界面整理（2026-10-20）

界面沿用浅蓝色桌面风格，分为群列表与聊天区，取消顶部重复的“群聊”通栏。左侧导航使用群成员图标；列表加入群头像、群主标记、“全部群聊 / 我创建的”筛选，以及搜索框。搜索和筛选只针对已经加载的群，不会自动搜索服务器全部数据；数量后的“+”表示还有下一页，不代表服务器总数。

右侧未选群时显示欢迎插画和创建入口。创建面板提供群名称字数提示、好友搜索、选中状态和人数统计；好友仍按页加载，每次最多选20人。邀请时排除当前成员，成员列表独立为可收起的侧栏，窄窗口下覆盖在聊天区右侧。退出和解散仍保留确认，群消息和历史继续复用原ChatPanel，不修改后端协议。

加载失败使用独立错误卡片与重试入口，不能显示成“没有加入群”。截图中的 `404 page not found` 会显示为群聊服务暂不可用并保留404信息；样式更新不会让旧后端自动具有新路由。仍须按本文执行建表和相关后端重启后验收。

参考前端 `web-im/src/components/index.vue` 的联系人列表与聊天面板组织；当前项目使用React和自有样式，没有引入参考项目的Vue/lemon-imui依赖。

本次修改文件：`GroupWorkspace.tsx`、`GroupWorkspace.css`、`DesktopWorkspace.tsx`（均位于 `web/src/components/`）。TypeScript检查通过；既有四组Node测试30/30通过；Vite生产构建61模块通过，输出在系统临时目录 `baiyun-group-ui-20261020`。未使用Playwright或真实账号执行浏览器验收。用户刷新页面后检查群入口、搜索/筛选、创建面板、成员侧栏及窄窗口布局；真实创建/邀请/收发仍属于P8-G06。

## 第一步：服务器建表（尚未执行）

用MySQL客户端连接**社交服务Mysql.DataSource对应的业务库**，不要因为Mongo保存消息就去Mongo创建这两张表。先备份并核对目标库，再执行仓库文件：

- `apps/social/rpc/models/chat_group.sql`
- `apps/social/rpc/models/group_member.sql`

在Windows运行mysql交互客户端时，可使用：

```sql
SELECT DATABASE();
SOURCE E:/code/baiyun/apps/social/rpc/models/chat_group.sql;
SOURCE E:/code/baiyun/apps/social/rpc/models/group_member.sql;
SHOW CREATE TABLE chat_group;
SHOW CREATE TABLE group_member;
```

这是mysql交互终端命令，不是PowerShell命令；GUI客户端可打开两个SQL文件，在正确业务库执行内容。在Ubuntu上使用上传后的真实绝对路径，不能照搬Windows路径。

如果之前已经手工建过chat_group，CREATE TABLE IF NOT EXISTS不会补列。必须先核对SHOW CREATE TABLE；仅在确认缺status列时执行：

```sql
ALTER TABLE chat_group
ADD COLUMN status TINYINT NOT NULL DEFAULT 0 COMMENT '0正常，1已解散'
AFTER owner_user_id;
```

其他已有字段不一致时先比对，不盲目删表重建。数据库操作见[MySQL部署](../../deploy/mysql.md)。本轮代理没有执行服务器DDL或创建真实群。

Mongo不需要为GroupID预先增加字段，插入群消息时自然写入。WS与IM RPC必须连接同一业务库、同一chat_log集合。历史量较大时核对getIndexes，若还没有conversationId和_id的合适复合索引，再按[Mongo部署](../../deploy/mongodb.md)安排建立；不在应用启动时反复建索引。

## 第二步：配置和生成

IM RPC新增 `Config.SocialRpc`，用于历史权限校验。正式 `apps/im/rpc/etc/im.yaml` 已从现有WS配置只复制SocialRpc块，未打印凭据，原文件备份留在系统临时目录的baiyun-im-rpc-before-group.yaml。示例配置使用占位值；实际启动仍使用正式YAML。IM WS示例也补齐Mongo结构。

已有MySQL、etcd、Mongo、JWT和端口复用，不新增独立组件。配置连接方法分别见[IM RPC](../../deploy/im-rpc.md)、[WS](../../deploy/im-websocket.md)、[etcd](../../deploy/etcd.md)。

本轮在项目根执行并成功：

```powershell
goctl rpc protoc apps/im/rpc/im.proto --go_out=apps/im/rpc --go-grpc_out=apps/im/rpc --zrpc_out=apps/im/rpc --name-from-filename
goctl api go --api apps/im/api/im.api --dir apps/im/api
```

社交生成命令见阶段1、2。重新生成不能替代业务实现，生成前仍需检查现有手写文件，不能手动编辑pb、*_gen.go和types/routes来假装修改了协议。

## 第三步：构建与启动

PowerShell在 `E:\code\baiyun`：

```powershell
go build ./apps/social/... ./apps/im/...
```

建表后，应重启加载新协议/逻辑的5项：社交RPC、社交API、IM RPC、IM API、IM WS。用户RPC和用户API保持可用。若手动启动，分别在终端执行：

```powershell
go run ./apps/social/rpc -f ./apps/social/rpc/etc/social.yaml
go run ./apps/social/api -f ./apps/social/api/etc/social.yaml
go run ./apps/im/rpc -f ./apps/im/rpc/etc/im.yaml
go run ./apps/im/api -f ./apps/im/api/etc/im.yaml
go run ./apps/im/ws -f ./apps/im/ws/etc/im.yaml
```

上述5条是5个独立常驻进程，不是让一个终端顺序等待它们退出。先用户RPC/社交RPC，再IM RPC，随后API与WS。已有端口进程先确认归属并停止，避免端口冲突。本轮没有自动重启它们，以免旧进程还在而误认群接口已经可用。

前端在web目录 `npm run dev`，浏览器访问 `http://localhost:3000/`。生产发布仍需要完善Docker/Nginx，群功能实现不等于完整服务器部署文件已经补齐。

## 第四步：三个账号验证

1. A、B、C互相建立需要的双向好友关系；至少A与B、A与C互为好友。用隔离浏览器配置登录，避免同源localStorage相互覆盖。
2. A点左侧“群”，创建“学习群”，勾选B；验证A、B在成员列表、A为群主。
3. B同步群列表并打开，A/B互发，确认发送人昵称、相同消息ID、刷新后仍能查到历史。
4. A邀请C；C同步群列表，能查看当前群和先前历史（当前明确允许新成员看既往记录）。
5. 使用不在群内的另一个账号访问成员/历史或发送groupId，应该被拒绝；不能仅凭群ID读取或保存消息。
6. B退出群，重新发起历史查询/发送应被拒绝；A再邀请B后可恢复。群主直接退出应被拒绝。
7. B不能邀请或解散群；A解散后全体新请求均被拒绝，Mongo旧消息保留，不会变成用户0的私聊。
8. 发超过20条，向上滚动分页；多个群和私聊来回切换，检查无串群。群消息不调用单聊/read，也不改变私聊徽标。
9. 同一个接收成员打开两个页面，确认两条连接都收到；发送人其他页面暂不主动同步，重新查历史恢复。

旧群/消息缺少测试数据时明确记录限制，不把空列表当作上述全部验证通过。

## 自动验证范围

本轮包含SQL mock事务提交/回滚、成员权限/容量、RPC参数和邀请校验、API防伪造操作者、群历史前置权限、实际本机测试WS多成员多连接广播、写锁等待超时、HTTP错误转换，以及前端协议隔离、JWT请求、原私聊/未读回归。

这些测试不连接真实云MySQL/Mongo，也没有创建真实账号、群或消息。没有Playwright测试；真实界面布局、三账号流程、服务器DDL及部署验收仍待进行。最终命令和结果见[当日任务](../../tasks/2026-10-20.md)。

## 故障与回退

- 群接口404：通常后端还是旧二进制或服务未重启；新表不存在会导致500，不是前端没有按钮。
- 历史RPC启动配置失败：核对新增SocialRpc块，不能只在WS中配置它。
- 403：核对成员/群主资格和当前JWT，不能通过改JSON userId绕过。
- 群发送已保存但部分人没收到：可能离线、推送失败或连接位于另一个WS实例；当前只支持单WS实例，回看历史验证是否保存。
- 超时或发送结果未确认：本版没有请求ID幂等，先查询历史，避免盲目重发。
- 回退前备份SQL与Mongo，保留新增表及消息，不默认删数据。含groupId记录出现后，不能直接回退到未排除群消息的旧私聊聚合版本，否则自己的群消息可能导致私聊会话错误。应保留兼容过滤与新配置字段的回退版本，或先关闭群入口安排兼容发布。
