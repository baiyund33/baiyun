package connection

import (
	"sync"
)

// 记录每个用户有哪些在线连接，并根据用户ID找到连接。
// 刚才我们知道，服务器给18发送消息，需要找到18的连接。Manager 就是这个“连接登记表”。
type Manager struct {
	// 读写锁   读读共享，读写互斥，写写互斥
	mu sync.RWMutex

	// 层次	 键	            值
	// 外层	 用户ID，例如18	这个用户的连接集合
	// 内层	 某个 *Client	空结构体标记，表示连接存在
	// 为什么18能有多个？因为同一个账号可能同时打开多个页面，每个页面分别建立连接。
	connections map[int64]map[*Client]struct{} // 受保护的共享资源
}

func NewManager() *Manager {
	// 这里只创建外层map，此时还没有任何用户。
	// 在 ServiceContext 中创建一次，再由所有连接共享。这样16的处理任务才能找到18登记的连接。
	return &Manager{
		connections: make(map[int64]map[*Client]struct{}),
	}
}

// Add 登记用户的一条连接。
func (m *Manager) Add(userID int64, client *Client) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 用户第一次连接时，先创建他的连接集合。
	if m.connections[userID] == nil {
		m.connections[userID] = make(map[*Client]struct{})
	}

	// 登记当前连接：不存在则添加，已存在则更新标记，不影响其他连接。
	m.connections[userID][client] = struct{}{}
}

// Remove 移除用户的一条连接。
func (m *Manager) Remove(userID int64, client *Client) {
	m.mu.Lock()
	defer m.mu.Unlock()

	connections := m.connections[userID]
	delete(connections, client)

	// 用户已没有连接，清理他的登记记录。
	if len(connections) == 0 {
		delete(m.connections, userID)
	}
	//当前 Remove 没有调用 Close()，因为 handler 已有：
	//defer conn.Close()
}

// Get 获取当前登记的用户连接，返回独立的切片。
func (m *Manager) Get(userID int64) []*Client {
	// 为什么使用Rlock
	//当前方法只读取登记表，因此使用读锁：
	//- 多个查询可以同时持有读锁。
	//- 查询期间，Add、Remove 的写锁需要等待。
	//- 避免遍历 map 时，另一个请求同时修改它。
	m.mu.RLock()
	defer m.mu.RUnlock()

	connections := m.connections[userID]
	list := make([]*Client, 0, len(connections))

	for conn := range connections {
		list = append(list, conn)
	}

	return list
}

// Manager锁：保护连接登记表，保证添加、删除、查询连接时不会冲突。
// Client锁：保护单条连接的消息写入，保证多个任务同时发送时排队写入。
