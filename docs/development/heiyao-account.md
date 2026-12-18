# 黑曜商品服务与白云用户接入

已在本机实现发布、详情、搜索分页、管理、收藏及 Vue 页面。见[本机启动与自检](../deploy/market.md)。本版展示游戏账号商品，不保存游戏登录凭据。新页面使用白云登录协议，未导入 Java 历史数据。

## 开发和调用流程

在仓库根目录，检查目标文件、goctl --version（1.10.2）、goctl rpc protoc --help 和 goctl api go --help 后执行过以下生成命令。不要在现有目录无备份重跑。

```powershell
goctl rpc protoc apps/account/rpc/account.proto --go_out=apps/account/rpc --go-grpc_out=apps/account/rpc --zrpc_out=apps/account/rpc --name-from-filename
goctl api go --api apps/account/api/account.api --dir apps/account/api
```

[协议](../../apps/account/rpc/account.proto)生成 account 包、accountclient、account.go、etc 和 internal 各层。核对包路径后改成私有直连，移除模板 etcd。[HTTP 定义](../../apps/account/api/account.api)生成 handler、types、logic 和入口；调整金额输入类型后再次生成，核对已有逻辑文件保留。实际配置见两个 etc/account.example.yaml。

- [Vue 页面](../../web-market/src/App.vue)通过 goToLogin 将登录入口和未登录的受保护入口跳转到同源 `/?view=login`。该地址直接渲染[原白云 AuthPage](../../web/src/pages/AuthPage.tsx)，复用原登录、注册、动画和响应式样式。注册后切回登录。登录由 [loginApi](../../web/src/api/auth.ts) 保存会话，AuthPage 随后将页面替换为黑曜首页。独立端口的 localStorage 不共享。
- 发布流程为 publishHandler → parseItem → PublishLogic.Publish → Account.CreateAccount → CreateAccountLogic.CreateAccount → checkUser → [Store.Write](../../apps/account/rpc/models/store.go)。API 从 JWT 的 userId 取卖家；RPC 调用 User.GetUser 核实存在。新发布默认在售。只有本人可编辑、下架或软删除未售且未封禁的商品，SQL 同时校验身份和当前状态。RPC 信任内部身份，禁止对公网开放。
- 查询通过 ListAccountsLogic.ListAccounts → Store.List → User.GetUsers 批量补充名称。按同一数据库快照分页与计数，默认更新时间、ID 倒序。公开只读在售，私有列表的 ID 从登录令牌取得。查询姓名失败返回 503。
- [数据结构](../../apps/account/rpc/models/account.sql)中 market_account 用 JSONB 数组按顺序保存截图和亮点，单行原子写。market_saved 以用户和商品为联合主键，重复收藏不新增记录，展示时直接统计。下架隐藏收藏，再上架恢复可见。

## HTTP 使用

| 路径 | 说明 |
| --- | --- |
| GET /api/game-account-info/list 或 /page | 公开查询，pageNo 从 1 起，pageSize 默认 20、最多 100。可传 gameCategory、accountDesc、beginPrice、endPrice、sortBy=price、isAsc=true |
| GET /api/game-account-info/:id | 公开详情，返回 sellerId、createUserInfo、price、brights、screenshots、collectNum 等 |
| POST /api/game-account-info | 登录发布，返回商品 id |
| PUT 或 DELETE /api/game-account-info/:id | 本人全量编辑或删除，编辑另带 status，0 下架、1 上架 |
| GET /api/game-account-info/my 或 /api/remark/my | 登录后分别列出本人发布、收藏，支持分页，返回数组 |
| POST /api/remark | 登录后发送 {"bizId":1,"saved":true}，false 取消 |
| GET /api/remark/list?bizIds=1,2 | 登录后返回已收藏的在售 ID 数组 |

示例发布内容如下，返回示例为 {"id":1}。只在 API 输出时转为元的数值，输入支持字符串或 JSON 数字，按十进制精确转整数分，最多两位小数。图片可选，仅接受 HTTPS 地址，支持旧 gameScreenshot 字段，不提供上传。亮点需 1 至 6 条。

```json
{"gameCategory":"RPG","accountDesc":"60级角色","price":"199.01","brights":["限定外观"]}
```

400 表示参数或金额错误，401 表示登录失效，404 合并处理商品不存在、不可见及无权操作。详情页单独处理收藏状态请求失败。

登录改动已通过前端构建和本地隔离浏览器回归。在 3010 端口另用 390 和 1366 像素宽度验证登录页布局、受保护入口、刷新和返回黑曜。此改动已随 HY-10 发布生产。

## 实测与限制

Go 1.26.7 下执行 gofmt -l apps/account 无输出，go vet ./apps/account/...、go test ./apps/account/... 和 npm.cmd run build --prefix web-market 通过。[端到端测试](../../tests/account/market.e2e.cjs)由 -Check 启动真实用户与商品服务及 PostgreSQL 17.12。44 次 HTTP 检查覆盖登录、伪造身份、非法令牌、金额、截图、排序、空页、越权、下架、重上架、并发收藏与删除。Chrome 另测注册、发布、详情、收藏、下架，390 像素宽未横向溢出。

分类精确匹配，关键词按描述子串匹配，无 ES 分词和广告加权。[HY-09](heiyao-migration.md) 已发布，冻结和余额仅在隔离环境核对，审核规则待完善。[模拟交易](heiyao-trade.md)已接入。占用时 reserved_order_id 指向订单，卖家列表显示状态 4，付款后状态 2，均不可编辑删除。[营销与试算](heiyao-promotion.md)已在本地通过。[商品咨询](heiyao-inquiry.md)已接入，现有 IM 好友权限未变。

## HY-10 原黑曜商城界面

参考 heiyao-vue 的 `src/views/layout/index.vue`、`src/views/search/index.vue`、`src/views/game/index.vue` 和 `src/views/user/index.vue`，恢复白色导航、三栏首页、分类条、桌面五列商品卡、双栏详情和个人中心侧栏。复用旧源码 `src/views/assets/logo.png` 和 `12a.jpg`。原轮播 OSS 存储桶返回 404，首页使用原项目自带图片作为固定横幅。充值、估值和议价没有对应现有接口，界面入口使用当前可用的账号交易功能。

[HomeShowcase.vue](../../web-market/src/HomeShowcase.vue) 展示首页服务和账号入口。[App.vue](../../web-market/src/App.vue) 将导航、搜索、分类、商品详情和个人中心操作接到既有 Go API。详情沿用当前对话框以接续收藏、咨询与购买。登录仍使用同源原白云登录页，消息仍是黑曜站内入口。前端只渲染服务端提供的价格、收藏数和商品状态。

PowerShell 在仓库根目录执行 `npm.cmd run build --prefix web-market` 和 `.\tools\market-local\start.ps1 -Browser`。本地通过构建、393 次接口检查、三条浏览器流程，以及 3010 端口的 390 和 1366 像素首页、分类与登录检查。界面与登录页已随 [HY-10](../deploy/heiyao-hy10.md) 发布。

### 商城界面视觉升级（本地已验证，待发布生产）

参照 `frontend-design` 规范对商城前端做了视觉重构，与白云原登录页及消息工作区（`web/src/styles/antigravity.css`）统一为“黑曜深墨 `#141519` + 矿物白纸 `#FFFFFF/#F4F5F7` + 钴蓝 `#1A56DB` / 琥珀 `#B85D0A` / 朱红价格 `#CF352E`”体系，不引入外链字体或外部素材：

- **顶栏与主舞台**：[App.vue](../../web-market/src/App.vue)、[HomeShowcase.vue](../../web-market/src/HomeShowcase.vue)、[style.css](../../web-market/src/style.css) 将拥挤的单行顶栏拆分为双层结构（品牌/胶囊搜索/账号与发布 + 栏目/服务导航），移除与首屏重复的顶栏快捷按钮；首页三栏合并为统一圆角边框舞台（左侧黑曜深墨服务栏、居中渐变遮罩焦点横幅、右侧满高均衡的账号与快捷卡）。
- **市场目录、错误恢复与空态**：游戏分类条采用紧凑黑曜选中态并修复 390px 移动端横向溢出；筛选条收拢为浅底工具栏并支持一键清空筛选；将底层网络/流中断错误（如 `RST_STREAM` / `CANCEL`）转化为可读中文提示并附“重新加载”按钮；商品网格改为桌面 4 列、移动端单列，支持 2 行标题与等宽数字价格。
- **弹窗一致性**：重构账号详情弹窗（去除顶部粉色渐变，明确主买按钮、领券、收藏与黑曜“联系卖家”的视觉层级，增加多图缩略切换），并同步统一 [Promotion.vue](../../web-market/src/Promotion.vue)、[Messages.vue](../../web-market/src/Messages.vue) 与 [orders.css](../../web/src/inquiry/orders.css) 样式。
- **本轮验证**：`npm.cmd run build --prefix web-market`、`npm.cmd run build --prefix web`、`node --test web/tests/*.test.cjs`（34 项）及 `.\tools\market-local\start.ps1 -Browser`（44 + 84 + 169 + 96 = 393 次接口检查 + 促销/交易/咨询三条 Chrome 流程）均通过；另在 1440px、1366px 与 390px 视口截屏核对主页、商品卡片、详情弹窗与错误重试栏，页面横向溢出均为 `0`。此轮样式改版仅完成本地构建与验证，尚未重新发布到线上。

## 参考源码

黑曜参考根目录为 heiyaoCode。Java 模块内路径以下从 hy-account/src/main/java/com/heiyao/account 起算。

| 已核对的参考文件 | 迁移处理 |
| --- | --- |
| AccountApplication.java、mapper/GameAccountInfoMapper.java、模块 src/main/resources/bootstrap.yaml | Java 使用 Feign、MyBatis 和 Nacos 配置。沿用当前 Go 的 ServiceContext 和 PostgreSQL 接入方式，暂不新增独立组件。 |
| controller/GameAccountInfoController.java、service/impl/GameAccountInfoServiceImpl.java | saveGame 保存基本信息和亮点，queryById 组装详情，queryGamesByPage 与 search 分别处理数据库和搜索引擎查询。先做数据库分页，暂不承诺分词和广告加权等效。 |
| domain/dto/GameAccountInfoDTO.java、domain/query/GameAccountInfoPageQuery.java | 原状态 0 未上架、1 在售、2 已售、3 封禁。旧截图字段为逗号分隔字符串，亮点落库为六列。Go 用有序列表，金额按十进制精确转分。需实查旧库后再定转换规则。 |
| heiyao-vue/src/api/account.js、src/views/game/index.vue、src/utils/request.js | HTTP 保留 /api/game-account-info 前缀，分页适配 list、total、pages。详情页用 Promise.all 同时查收藏，新版 Vue 已让收藏失败可单独处理，避免遮蔽商品详情。 |

参考 go-zero-im/easy-im-master/go-im/apps/user/rpc 下的 user.proto、user.go、internal/config、internal/svc/servicecontext.go、internal/logic/registerlogic.go、models/user_model.go 和 etc 下配置。借鉴入口注册、依赖注入及分层，数据库按本仓库 [用户服务初始化](../../apps/user/rpc/internal/svc/servicecontext.go) 处理。商品 RPC 通过 [GetUsers](../../apps/user/rpc/internal/logic/getuserslogic.go) 批量取卖家名称，每次最多 100 个 ID。
### 玻璃材质与移动端操作

[glass.css](../../web-market/src/glass.css) 为黑曜商城、详情、发布、白云登录、优惠券、咨询和订单面板提供半透明材质、柔和阴影与圆角。消息工作台通过 [Messages.vue](../../web-market/src/Messages.vue) 将同一主题应用于其独立样式范围。浏览器缺少背景滤镜支持或系统选择减少透明效果时，面板使用实色。登录继续使用原 AuthPage 的表单与流程。

手机端通过“价格与排序”展开筛选。窄屏根据可用宽度显示一列或两列商品。商品列表显示加载占位和结果数量，截图加载失败时显示分类占位，翻页后回到列表顶部。改动通过本地前端构建、320/390/1366 像素浏览器检查，以及本地登录后打开优惠券、订单、消息和联系人的检查。本轮仅在本地验证。

按 Frontend Design 与 Web Design Guidelines 检查后，商城增加键盘跳转入口和统一焦点提示，手机端主要控件的点击高度为 44 像素。发布表单补充可见标签，商品图片通过尺寸预留空间。Chrome 390 与 1366 像素实测键盘跳转、移动筛选，以及发布表单的标签与 Escape 关闭。
