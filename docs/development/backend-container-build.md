# 后端容器文件的作用

2026-10-20：补齐7个Go后端的部署文件，沿用user现有方式；本轮未修改业务、生成协议或正式连接配置。完整运行步骤见[七后端Compose](../deploy/backend-compose.md)。

## 先理解两种文件

Dockerfile定义一个镜像如何生成：从golang:1.26.8开始，WORKDIR进入/app，COPY go.mod/go.sum，再通过go mod download准备依赖；COPY源码后go build编译指定服务。ENTRYPOINT指定容器启动时运行哪个程序和哪份配置。RUN在构建镜像时执行，ENTRYPOINT在启动容器时执行。

Compose负责把7个镜像分别启动为7个容器。build.context统一为仓库根目录，共用go.mod；dockerfile指定某个服务的构建文件。image指定最终标签，volumes将宿主机正式配置只读提供给容器。depends_on声明启动先后，不代表被依赖服务已健康。

调用关系仍由ServiceContext中UserRpc/SocialRpc/ImRpc配置决定，depends_on不会自动改写RPC目标，也不会替业务代码发送请求。默认网络允许容器用服务名查找对方；各自的127.0.0.1只指自己。

## 修改文件

- 根docker-compose.yml：新增social-rpc/social-api/im-rpc/im-api/im-ws，保留user两服务，7个容器添加运行时NO_PROXY=*。
- apps/social/{rpc,api}/Dockerfile、apps/im/{rpc,api,ws}/Dockerfile：5个单阶段镜像，程序名不同，但构建步骤相同；API/WS发布HTTP端口，RPC在Compose内访问。
- apps/user/{rpc,api}/Dockerfile：仅修正剩余types=cache拼写，保留用户已有正确type=cache内容。type=cache复用下载和编译缓存，不把缓存目录自动写入最终镜像。
- .dockerignore：继续排除真实etc/.env，补排除web/node_modules和web/dist，减少Go镜像构建上下文。
- apps/im/api/etc/im.example.yaml：补充缺少的安全示例，默认ImRpc.Endpoints为im-rpc:8082；不是替换本机运行YAML。

参考go-im/docker-compose.yaml及deploy/dockerfile/Dockerfile_social_rpc_dev、Dockerfile_im_ws_dev的服务拆分。本项目依用户要求在镜像里编译，未采用参考项目预生成bin再COPY的流程，也未引入新中间件。

## 验证和边界

使用PyYAML解析并检查7个服务的Dockerfile、缓存语法、入口、端口、挂载文件存在和YAML、依赖无环及NO_PROXY，全部通过。未打印配置凭据。本机没有docker命令，真正BuildKit编译/镜像启动/服务器网络仍需按部署文档执行；没有为此次纯部署文件修改重复运行Go业务测试。

用户反馈两张群表已创建，代理未操作数据库或宣称真实群验收通过。前端生产发布/Nginx不在本次范围；测试环境按7个后端配置启动后，再补Web转发与真实注册/好友/单聊/群聊验证。单阶段镜像保留工具链与源码是当前简洁方案的代价，后续理解构建流程后可学习多阶段缩小镜像。
