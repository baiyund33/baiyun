# 黑曜开发交接

2026-12-18 · [完整交接](docs/tasks/HANDOFF.md) · [路线图](ROADMAP.md) · [当日任务](docs/tasks/2026-12-18.md)

**HY-09 已[上线](https://im.heiyao.icu/)。** 黑曜为统一产品入口。IM 是黑曜“消息”模块，好友、群聊、商品咨询和订单通知与市场、营销、订单共用登录。统一构建产物为 web-market/dist。web/src 保留复用的消息组件。

## 已完成

- HY-13 全屏首页、独立账号市场和流光已上线，保留原白云登录与现有数据。见[发布和回退记录](docs/deploy/heiyao-hy13.md)。

- HY-10 原黑曜界面和原白云登录已发布，后端沿用 HY-09。见[上线与回退记录](docs/deploy/heiyao-hy10.md)。
- 商城前端视觉升级（本地已验证，未发布生产）：按 `frontend-design` 规范重构了 `web-market` 顶栏、黑曜三栏主舞台、分类/筛选、错误重试栏、商品卡及详情/优惠券/订单弹窗，构建、34 项消息单测、393 次接口检查、3 条 Chrome 流程及 1440/390px 零溢出截屏均已通过，详见[商品与界面说明](docs/development/heiyao-account.md)。

- [商品与身份](docs/development/heiyao-account.md)支持新用户发布、搜索和收藏。[商品咨询](docs/development/heiyao-inquiry.md)无需添加好友。
- [营销](docs/development/heiyao-promotion.md)支持领券、兑换和试算。[交易](docs/development/heiyao-trade.md)下单时重新核价，同一商品同时只有一笔有效订单。买家模拟付款、卖家模拟交付、买家确认收货。取消或超时释放商品和券。
- 订单状态变化持久化并推送给买卖双方。新提醒按本地用户记录，可在站内查询历史。无真实资金或账号凭据交付。

## 本地复现

在根目录 PowerShell 执行 `.\tools\market-local\start.ps1`，打开[黑曜](http://127.0.0.1:3010/)。本机已运行时直接使用该入口。若仍运行旧版体验启动器，正常退出旧启动器后再从根目录启动。环境要求与端口见[部署说明](docs/deploy/market.md)。

`.\tools\market-local\start.ps1 -Browser` 使用隔离库和独立端口，结果为 393 次接口检查和三条 Chrome 流程通过。Go 回归、静态检查、前端构建和 34 项消息测试通过。

## 接续工作

[迁移演练](docs/development/heiyao-migration.md)和[生产验收](docs/deploy/heiyao-hy09.md)已完成。保留原账号和消息，8 张业务表初始为空，桌面数据禁止导入生产。重建消息服务须加载 HY-09 组合配置。建议后续安排异机备份和 MongoDB 完整恢复演练，运营管理员待指定，多实例未验证。
