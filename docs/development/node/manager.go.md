# manager.go 学习说明

`Manager` 是一张在线连接登记表，用来记录“哪个用户，有哪些 WebSocket 连接”。目前只负责登记和移除连接，不负责发送消息。

本文依据当前 `../manager.go`，更新于2026-10-12。

## 1. 为什么需要连接管理器

用户16同时打开两个浏览器页面，每个页面会建立一条独立连接：

```text
用户16
├── 页面A的连接
└── 页面B的连接

用户17
└── 页面C的连接
```

以后用户17给用户16发消息，服务器要先找到用户16的连接，才能发送。这个文件就是为“找到连接”做准备。

## 2. 包和导入

```go
package connection

import (
    "sync"
    "github.com/gorilla/websocket"
)
```

`package connection` 表示文件属于connection包。同一目录下声明相同包名的Go文件共同组成这个包。

| 包 | 当前用途 |
| --- | --- |
| sync | 提供锁，保护共享的连接登记表 |
| websocket | 提供WebSocket连接类型Conn |

## 3. 定义连接管理器

```go
type Manager struct {
    mu sync.RWMutex
    connections map[int64]map[*websocket.Conn]struct{}
}
```

`type Manager struct` 定义一种结构体类型，名字叫Manager，里面装有两样东西：

```text
Manager
├── mu：保护登记表的锁
└── connections：连接登记表
```

### 3.1 将两层map拆开理解

Go的map类型写法是：

```go
map[键的类型]值的类型
```

例如 `map[int64]string` 可以保存“用户ID → 用户名称”。

我们的外层map键是int64用户ID，值是另一个map；内层map键是连接指针，值是空结构体。因此完整关系是“用户ID → 这个用户的连接集合”。

```text
connections
├── 16 → {连接A: struct{}{}, 连接B: struct{}{}}
└── 17 → {连接C: struct{}{}}
```

### 3.2 为什么连接类型前面有星号

`*websocket.Conn` 表示指向WebSocket连接对象的指针。升级时得到的conn本来就是这个类型：

```go
conn, err := upgrader.Upgrade(w, r, nil)
```

将指针放进map，保存的是同一个连接对象的引用，不会复制一条连接。不同页面创建的连接对象可以作为不同的map键。

### 3.3 为什么值是struct{}

我们只关心“这条连接是否在集合里”，不需要额外保存名称或状态，因此使用空结构体作为值。

```go
struct{}   // 空结构体类型
struct{}{} // 这个类型的一个值
```

类似 `User` 是类型，`User{}` 是一个值。`map[*websocket.Conn]struct{}` 就是用map表示连接集合。

## 4. NewManager：创建管理器

```go
func NewManager() *Manager {
    return &Manager{
        connections: make(map[int64]map[*websocket.Conn]struct{}),
    }
}
```

| 部分 | 含义 |
| --- | --- |
| NewManager | 普通函数，按常见构造函数习惯命名 |
| () | 没有参数 |
| *Manager | 返回管理器指针 |
| Manager{...} | 创建结构体值 |
| &Manager{...} | 取得结构体的地址 |
| make(...) | 初始化外层map，使其可以写入数据 |

调用 `manager := NewManager()` 就得到一张新的空登记表。使用指针方便各处共同操作同一个管理器；包含锁的管理器也不应在使用后随意复制。

### 4.1 为什么使用make

map默认值是nil，直接向nil map写入会panic：

```go
var users map[int64]string
users[16] = "蓝天" // panic
```

初始化后才能写入：

```go
users := make(map[int64]string)
users[16] = "蓝天"
```

构造函数只初始化外层map，每个用户的内层连接集合在首次Add时再创建。mu不必手动初始化，RWMutex的默认值就能使用。

## 5. Add：登记连接

```go
func (m *Manager) Add(userID int64, conn *websocket.Conn) {
    m.mu.Lock()
    defer m.mu.Unlock()

    if m.connections[userID] == nil {
        m.connections[userID] = make(map[*websocket.Conn]struct{})
    }

    m.connections[userID][conn] = struct{}{}
}
```

### 5.1 接收者和参数

| 部分 | 含义 |
| --- | --- |
| (m *Manager) | 方法属于Manager，m代表当前管理器 |
| Add | 方法名 |
| userID int64 | 登记到哪个用户下面 |
| conn *websocket.Conn | 登记哪条连接 |

调用 `manager.Add(16, connA)` 时，manager对应m，16对应userID，connA对应conn。可以类比Java的 `manager.add(16, connA)`；m类似方法中的this，不过名字可以自己取。

### 5.2 为什么需要锁

多个请求可能在不同goroutine中同时调用Add或Remove。普通map不能在没有保护的情况下并发读写。

```text
请求A拿到锁 → 修改登记表 → 释放锁
请求B等待   → 拿到锁     → 修改登记表
```

`Lock()` 获取写锁；`defer m.mu.Unlock()` 在方法退出时释放锁。defer避免在各个返回位置重复释放。

虽然类型是RWMutex，现在修改map用写锁Lock；以后只查询时才用读锁RLock。

**这里的锁只保护登记表，不自动保护连接的消息发送。后续多处向同一连接发送消息，还需要单独保证写入不并发。**

### 5.3 为什么先判断nil

```go
if m.connections[userID] == nil {
    m.connections[userID] = make(map[*websocket.Conn]struct{})
}
```

第一次登记用户16时，外层map没有键16。读取不存在的键得到值类型的默认值；值类型是map，默认值就是nil。因此先创建用户16的连接集合。

### 5.4 最后一行如何理解

```go
m.connections[userID][conn] = struct{}{}
```

分三步：

1. `m.connections[userID]` 找到用户的连接集合。
2. `[conn]` 在集合中以当前连接为键。
3. `= struct{}{}` 登记这条连接。

连续执行Add(16, connA)和Add(16, connB)，得到 `16 → {A, B}`。重复登记同一条connA不会重复增加记录，因为map的键唯一。

## 6. Remove：移除连接

```go
func (m *Manager) Remove(userID int64, conn *websocket.Conn) {
    m.mu.Lock()
    defer m.mu.Unlock()

    connections := m.connections[userID]
    delete(connections, conn)

    if len(connections) == 0 {
        delete(m.connections, userID)
    }
}
```

页面A关闭时，调用 `manager.Remove(16, connA)`。

### 6.1 局部变量没有复制独立map

```go
connections := m.connections[userID]
```

两个变量访问同一份底层map数据：

```text
m.connections[16] ─┐
                   ├── 同一份连接集合
connections ───────┘
```

因此 `delete(connections, conn)` 会从管理器保存的集合中移除指定连接。

```text
之前：16 → {A, B}
之后：16 → {B}
```

### 6.2 为什么检查len

如果集合已经没有连接，删除外层用户记录，避免一直保存空集合：

```text
移除最后一条连接：16 → {}
删除外层键16：登记表不再包含用户16
```

用户本来不存在也不会报错：读取得到nil map，delete(nil map, key)安全，len(nil map)为0，删除不存在的外层键也安全。

## 7. 移除登记与关闭连接是两件事

| 调用 | 作用 |
| --- | --- |
| manager.Remove(userID, conn) | 从登记表划掉这条连接 |
| conn.Close() | 关闭实际网络连接 |

Remove不调用Close，因为handler已有 `defer conn.Close()`。后续接入handler时，连接结束需要同时移除登记和关闭网络连接。

当前文件已实现Add和Remove，但尚未接入ServiceContext和handler，所以运行中的连接还不会自动进入登记表。

## 8. 用操作过程检查理解

| 操作 | 登记表结果 |
| --- | --- |
| NewManager() | 空登记表 |
| Add(16, connA) | 16 → {A} |
| Add(16, connB) | 16 → {A, B} |
| Remove(16, connA) | 16 → {B} |
| Remove(16, connB) | 用户16的记录被删除 |

理解这张表如何变化，就掌握了当前文件的核心逻辑。
