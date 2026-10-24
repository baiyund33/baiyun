**本步学习要点**

1. **`ServiceContext` 的作用**
    
    它保存服务共同使用的依赖。之前保存数据库连接、RPC 客户端，现在保存在线连接管理器。
    
2. **`Connections *connection.Manager` 如何读**
    
    |部分|含义|
    |---|---|
    |`Connections`|字段名，后续通过 `svcCtx.Connections` 访问|
    |`connection`|导入的包名|
    |`Manager`|该包定义的结构体类型|
    |`*`|保存管理器的指针，共享同一个管理器|
    
    `Connections` 首字母大写，因此 handler 包也能访问它。
    
3. **`connection.NewManager()` 做什么**
    
    创建管理器并初始化空登记表，再把返回的指针存入 `Connections`。
    
4. **为什么在这里创建**
    
    正常启动时，入口创建一次 `ServiceContext`，之后把它传给各个 handler。因此各请求使用同一个管理器：
    
    ```
    ServiceContext
         │
         └── Connections → 同一张登记表
                            ├── 用户16的连接
                            └── 用户17的连接
    ```
    
    如果每次收到请求都调用 `NewManager()`，每个请求会得到不同的登记表，无法找到其他请求登记的连接。
    

完成后在项目根目录检查：