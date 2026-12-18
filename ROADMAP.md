# 黑曜游戏交易平台路线图

2026-12-17 · [完整任务与验收标准](docs/tasks/ROADMAP.md) · [会话交接](HANDOFF.md)

黑曜为唯一前端入口，IM 是站内消息模块。同一账号可以发布商品、咨询其他卖家、下单和处理订单。

| 阶段 | 当前进度 | 验收重点 |
| --- | --- | --- |
| HY-00、HY-03 数据与身份 | 按本次范围完成 | 保留既有账号，桌面数据仅隔离演练 |
| HY-01、02、04、05 [商品](docs/development/heiyao-account.md) | 本地通过 | 发布、编辑、下架、搜索、收藏与权限 |
| HY-06 [商品咨询](docs/development/heiyao-inquiry.md) | 本地通过 | 买卖双方无需加好友即可站内沟通，历史隔离，下架后只读 |
| HY-07 [优惠券](docs/development/heiyao-promotion.md) | 本地通过 | 活动管理、限领、兑换、券包和商品试算 |
| HY-08 [模拟交易与站内消息](docs/development/heiyao-trade.md) | 本地通过 | 下单、锁券、模拟付款、核销、交付、超时释放、订单通知与单站登录 |
| HY-09 迁移部署 | 已上线 | [恢复演练、生产空表和公网验收](docs/deploy/heiyao-hy09.md) |
| HY-10 [原黑曜商城界面](docs/deploy/heiyao-hy10.md) | 已上线 | 恢复首页、商品详情和个人中心布局，接续登录、交易与站内消息 |
| HY-11 [黑曜商城前端与 Pinia](docs/development/heiyao-frontend.md) | 本地通过 | 重构商城导航、商品目录、详情与表单，验证响应式布局与业务回归 |
| HY-12 [Yun 风格商城](docs/development/heiyao-frontend.md#hy-12-yun-风格商城) | 本地通过 | 侧栏导航、云浪横幅、浅色卡片和手机顶部导航，延续原登录 |
| HY-13 [全屏首页与独立市场](docs/deploy/heiyao-hy13.md) | 已上线 | 全屏夜景、独立商品目录、流光及原登录，数据与服务运行状态核对通过 |

## 交易与 IM 的衔接

黑曜“消息”已接入好友、群聊、商品咨询和订单通知，买卖双方可查询从创建到交付、确认或关闭的记录。商品与订单卡片、议价、客服和售后纠纷处理列为后续候选功能。

阶段变更以 [docs/tasks/ROADMAP.md](docs/tasks/ROADMAP.md) 为准。
