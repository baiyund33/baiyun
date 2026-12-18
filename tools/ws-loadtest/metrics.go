package main

import (
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"
)

type serverMessage struct {
	Type     string `json:"type"`
	Status   string `json:"status"`
	ID       string `json:"id"`
	From     int64  `json:"fromUserId"`
	To       int64  `json:"toUserId"`
	Content  string `json:"content"`
	Delivery string `json:"delivery"`
}
type latencySample struct {
	stage int
	ms    float64
}
type observationEvent struct {
	content                      string
	ack, received, businessError bool
	accepted, publishUnknown     bool
}
type observation struct {
	stage                      int
	from, to                   int64
	started, ackAt, receiveAt  time.Time
	ackID, receiveID, delivery string
	written, businessError     bool
	publishID                  string
	acceptedAt                 time.Time
	publishUnknown             bool
	release                    chan struct{}
	released                   bool
	done                       chan struct{}
	finished                   bool
}
type measurements struct {
	totals                                                                                               loadReport
	acceptedSamples, ackSamples, receiveSamples                                                          []latencySample
	disconnectDetails                                                                                    []disconnectDetail
	disconnectDetailsOmitted                                                                             int
	mu                                                                                                   sync.Mutex
	items                                                                                                map[string]*observation
	ids                                                                                                  map[string]string
	pending                                                                                              map[int64]string
	changed                                                                                              chan struct{}
	closing                                                                                              bool
	writeErrors, ackTimeouts, businessErrors, invalidFrames, duplicateAck, duplicateReceive, disconnects int
}

func newMeasurements() *measurements { return newMeasurementsCapacity(0) }
func newMeasurementsCapacity(capacity int) *measurements {
	return &measurements{items: make(map[string]*observation, capacity), pending: make(map[int64]string), ids: make(map[string]string, capacity), acceptedSamples: make([]latencySample, 0, capacity), changed: make(chan struct{}, 1), ackSamples: make([]latencySample, 0, capacity), receiveSamples: make([]latencySample, 0, capacity)}
}
func (m *measurements) notify() {
	select {
	case m.changed <- struct{}{}:
	default:
	}
}
func (m *measurements) begin(content string, from, to int64) *observation {
	return m.beginStage(content, from, to, -1)
}
func (m *measurements) beginStage(content string, from, to int64, stage int) *observation {
	m.mu.Lock()
	defer m.mu.Unlock()
	item := &observation{stage: stage, from: from, to: to, started: time.Now(), done: make(chan struct{}), release: make(chan struct{})}
	m.items[content], m.pending[from] = item, content
	return item
}
func (m *measurements) writeResult(content string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.writeErrors++
	} else {
		if !m.items[content].written {
			m.items[content].written = true
			m.totals.Written++
		}
	}
	m.notify()
}
func (m *measurements) clearPending(userID int64, timeout bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.pending, userID)
	if timeout {
		m.ackTimeouts++
	}
}
func (m *measurements) disconnected(userID int64, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.closing {
		m.disconnects++
		m.disconnectDetails = appendDisconnect(m.disconnectDetails, &m.disconnectDetailsOmitted, userID, err)
	}
	m.notify()
}
func validMessageID(id string) bool {
	if len(id) != 24 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

// 只有收件人的读取循环观察到同一序号的消息，才计入Received。
// 发送人收到forwarded仅计确认，不代替接收方的实际读取。
func (m *measurements) observe(owner int64, frame serverMessage) (event observationEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	defer m.notify()
	if frame.Type == "error" {
		m.businessErrors++
		if current := m.items[m.pending[owner]]; current != nil && !current.finished {
			event.content, event.businessError = m.pending[owner], true
			current.businessError = true
			finishObservation(current)
		}
		return
	}
	item := m.items[frame.Content]
	publish := frame.Type == "chat_publish_result"
	if (!publish && frame.Type != "chat") || !validMessageID(frame.ID) || item == nil ||
		frame.From != item.from || frame.To != item.to || owner != item.from && owner != item.to {
		m.invalidFrames++
		return
	}
	if publish && (owner != item.from || (frame.Status != "accepted" && frame.Status != "unknown")) ||
		!publish && owner == item.from && frame.Delivery != "stored" && frame.Delivery != "forwarded" {
		m.invalidFrames++
		return
	}
	frame.ID = strings.ToLower(frame.ID)
	// 同一测试正文的受理、保存、实收必须共用ID；不同正文也不能复用同一ID。
	for _, id := range []string{item.publishID, item.ackID, item.receiveID} {
		if id != "" && id != frame.ID {
			m.totals.IDMismatches++
			return
		}
	}
	if content, exists := m.ids[frame.ID]; exists && content != frame.Content {
		m.totals.IDMismatches++
		return
	}
	m.ids[frame.ID] = frame.Content
	unresolvedBefore := unresolvedPublication(item)
	defer func() { m.totals.UnresolvedPublish += unresolvedPublication(item) - unresolvedBefore }()
	if publish {
		m.totals.KafkaObserved = true
		item.publishID = frame.ID
		event.content = frame.Content
		if frame.Status == "accepted" {
			if !item.acceptedAt.IsZero() {
				m.totals.DuplicatePublish++
				return
			}
			item.acceptedAt = time.Now()
			m.totals.Accepted++
			if item.ackAt.IsZero() {
				m.totals.AcceptedPendingSave++
			}
			m.acceptedSamples = append(m.acceptedSamples, latencySample{item.stage, float64(item.acceptedAt.Sub(item.started)) / float64(time.Millisecond)})
			event.accepted = true
		} else {
			if item.publishUnknown {
				m.totals.DuplicatePublish++
				return
			}
			item.publishUnknown = true
			m.totals.PublishUnknown++
			event.publishUnknown = true
		}
		releaseObservation(item)
		return
	}
	if owner == item.from {
		if !item.ackAt.IsZero() {
			m.duplicateAck++
			// 重放可能补充一次成功在线写入的证据，但不重复计数/采样。
			if item.delivery == "stored" && frame.Delivery == "forwarded" {
				item.delivery = "forwarded"
				m.totals.Stored--
				m.totals.Forwarded++
			}
			return
		}
		item.ackAt, item.ackID, item.delivery = time.Now(), frame.ID, frame.Delivery
		event.content, event.ack = frame.Content, true
		m.totals.Acknowledged++
		if !item.acceptedAt.IsZero() {
			m.totals.AcceptedPendingSave--
		}
		if frame.Delivery == "forwarded" {
			m.totals.Forwarded++
		} else {
			m.totals.Stored++
		}
		m.ackSamples = append(m.ackSamples, latencySample{item.stage, float64(item.ackAt.Sub(item.started)) / float64(time.Millisecond)})
		finishObservation(item)
	} else {
		if !item.receiveAt.IsZero() {
			m.duplicateReceive++
			return
		}
		item.receiveAt, item.receiveID = time.Now(), frame.ID
		event.content, event.received = frame.Content, true
		m.totals.Received++
		m.receiveSamples = append(m.receiveSamples, latencySample{item.stage, float64(item.receiveAt.Sub(item.started)) / float64(time.Millisecond)})
	}
	return
}

func unresolvedPublication(item *observation) int {
	if item.publishUnknown && item.acceptedAt.IsZero() && item.ackAt.IsZero() && item.receiveAt.IsZero() {
		return 1
	}
	return 0
}
func releaseObservation(item *observation) {
	if !item.released {
		item.released = true
		close(item.release)
	}
}
func finishObservation(item *observation) {
	releaseObservation(item)
	if !item.finished {
		item.finished = true
		close(item.done)
	}
}

type latencySummary struct {
	Samples int     `json:"samples"`
	P50     float64 `json:"p50Ms"`
	P95     float64 `json:"p95Ms"`
	P99     float64 `json:"p99Ms"`
	Max     float64 `json:"maxMs"`
}

func latencies(samples []float64) latencySummary {
	if len(samples) == 0 {
		return latencySummary{}
	}
	sort.Float64s(samples)
	percentile := func(p int) float64 { return samples[(len(samples)*p+99)/100-1] }
	return latencySummary{len(samples), percentile(50), percentile(95), percentile(99), samples[len(samples)-1]}
}

type loadReport struct {
	MessageStatisticsVersion int            `json:"messageStatisticsVersion"`
	KafkaObserved            bool           `json:"kafkaObserved"`
	ReplayTolerant           bool           `json:"replayTolerant"`
	Accepted                 int            `json:"accepted"`
	PublishUnknown           int            `json:"publishUnknown"`
	UnresolvedPublish        int            `json:"unresolvedPublish"`
	AcceptedPendingSave      int            `json:"acceptedPendingSave"`
	DuplicatePublish         int            `json:"duplicatePublish"`
	AcceptanceLatency        latencySummary `json:"acceptanceLatency"`

	SetupFailures               []setupFailure     `json:"setupFailures,omitempty"`
	SetupFailureCounts          map[string]int     `json:"setupFailureCounts,omitempty"`
	SetupFailuresOmitted        int                `json:"setupFailuresOmitted"`
	SetupDiagnosticsVersion     int                `json:"setupDiagnosticsVersion,omitempty"`
	DisconnectDetails           []disconnectDetail `json:"disconnectDetails,omitempty"`
	DisconnectDetailsOmitted    int                `json:"disconnectDetailsOmitted"`
	ConnectionAttempts          int                `json:"connectionAttempts"`
	ConnectionFailures          int                `json:"connectionFailures"`
	CancelledConnectionAttempts int                `json:"cancelledConnectionAttempts"`
	LoginFailures               int                `json:"loginFailures"`
	LoginAttempts               int                `json:"loginAttempts"`
	LoginSucceeded              int                `json:"loginSucceeded"`
	CancelledLogins             int                `json:"cancelledLogins"`
	LoginConcurrency            int                `json:"loginConcurrency"`
	ConnectConcurrency          int                `json:"connectConcurrency"`
	PeakLoginInFlight           int                `json:"peakLoginInFlight"`
	PeakHandshakeInFlight       int                `json:"peakHandshakeInFlight"`
	LoginSeconds                float64            `json:"loginSeconds"`
	ConnectionSetupSeconds      float64            `json:"connectionSetupSeconds"`
	RampMs                      float64            `json:"rampMs"`
	ActiveConnections           int                `json:"activeConnections"`
	PeakConnections             int                `json:"peakConnections"`
	OnlineAtEnd                 int                `json:"onlineAtEnd"`
	HandshakeLatency            latencySummary     `json:"handshakeLatency"`
	HoldSeconds                 float64            `json:"holdSeconds"`
	RequestedHoldSeconds        float64            `json:"requestedHoldSeconds"`
	IncomingMessages            int                `json:"incomingMessages"`
	Topology                    string             `json:"topology"`
	TargetUserID                int64              `json:"targetUserId,omitempty"`
	ExpectedConnections         int                `json:"expectedConnections"`
	RunID                       string             `json:"runId"`
	Status                      string             `json:"status"`
	Users                       int                `json:"users"`
	Connected                   int                `json:"connected"`
	PlannedMaxMessages          int                `json:"plannedMaxMessages"`
	TargetMessagesPerSecond     float64            `json:"targetMessagesPerSecond"`
	ActualWritesPerSecond       float64            `json:"actualWritesPerSecond"`
	SendWindowSeconds           float64            `json:"sendWindowSeconds"`
	ElapsedSeconds              float64            `json:"elapsedSeconds"`
	Attempted                   int                `json:"attempted"`
	Written                     int                `json:"written"`
	Acknowledged                int                `json:"acknowledged"`
	Received                    int                `json:"received"`
	MissingAck                  int                `json:"missingAck"`
	MissingReceive              int                `json:"missingReceive"`
	Forwarded                   int                `json:"forwarded"`
	Stored                      int                `json:"stored"`
	WriteErrors                 int                `json:"writeErrors"`
	AckTimeouts                 int                `json:"ackTimeouts"`
	BusinessErrors              int                `json:"businessErrors"`
	InvalidFrames               int                `json:"invalidFrames"`
	DuplicateAck                int                `json:"duplicateAck"`
	DuplicateReceive            int                `json:"duplicateReceive"`
	IDMismatches                int                `json:"idMismatches"`
	Disconnects                 int                `json:"unexpectedDisconnects"`
	AckLatency                  latencySummary     `json:"ackLatency"`
	ReceiveLatency              latencySummary     `json:"receiveLatency"`
}

func (r loadReport) hasFailures() bool {
	duplicates := r.DuplicateAck + r.DuplicateReceive
	if r.ReplayTolerant || r.KafkaObserved {
		duplicates = 0
	}
	return r.Written == 0 || r.MissingAck+r.MissingReceive+r.WriteErrors+r.AckTimeouts+r.BusinessErrors+r.InvalidFrames+
		duplicates+r.IDMismatches+r.Disconnects+r.UnresolvedPublish > 0
}

// 运行中读取增量计数，不遍历历史；精确百分位复制后在锁外排序。
func (m *measurements) countersLocked() loadReport {
	r := m.totals
	r.MessageStatisticsVersion = 3
	r.Attempted = len(m.items)
	r.WriteErrors, r.AckTimeouts, r.BusinessErrors = m.writeErrors, m.ackTimeouts, m.businessErrors
	r.InvalidFrames, r.DuplicateAck, r.DuplicateReceive, r.Disconnects = m.invalidFrames, m.duplicateAck, m.duplicateReceive, m.disconnects
	r.DisconnectDetails = append([]disconnectDetail(nil), m.disconnectDetails...)
	r.DisconnectDetailsOmitted = m.disconnectDetailsOmitted
	r.MissingAck, r.MissingReceive = max(0, r.Written-r.Acknowledged), max(0, r.Written-r.Received)
	return r
}
func (m *measurements) progress() loadReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.countersLocked()
}
func (m *measurements) capture() (loadReport, []latencySample, []latencySample, []latencySample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.countersLocked(), append([]latencySample(nil), m.acceptedSamples...), append([]latencySample(nil), m.ackSamples...), append([]latencySample(nil), m.receiveSamples...)
}
func sampleValues(samples []latencySample) []float64 {
	values := make([]float64, len(samples))
	for i, s := range samples {
		values[i] = s.ms
	}
	return values
}
func (m *measurements) snapshot() loadReport {
	r, accepted, ack, recv := m.capture()
	r.AcceptanceLatency = latencies(sampleValues(accepted))
	r.AckLatency, r.ReceiveLatency = latencies(sampleValues(ack)), latencies(sampleValues(recv))
	return r
}

func (m *measurements) complete() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.written && !item.businessError && (item.ackAt.IsZero() || item.receiveAt.IsZero()) {
			return false
		}
	}
	return true
}
