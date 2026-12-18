package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type burstMock struct {
	kafkaSend                                                                          func(*mockPeer, int64, int64, string)
	mu                                                                                 sync.Mutex
	base                                                                               *mockService
	server                                                                             *httptest.Server
	peers                                                                              map[int64]*mockPeer
	history                                                                            []serverMessage
	delay                                                                              time.Duration
	omitReceive, omitAck, business, duplicate, badID, disconnect, truncate, auditError bool
}

func newBurstMock(t *testing.T) (*burstMock, burstConfig, *apiClient) {
	t.Helper()
	base := newMock(t)
	base.users["wsbench0001"] = 1
	base.users["wsbench0002"] = 2
	base.friends[1] = map[int64]bool{2: true}
	base.friends[2] = map[int64]bool{1: true}
	s := &burstMock{base: base, peers: map[int64]*mockPeer{}}
	s.server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(func() {
		s.mu.Lock()
		for _, p := range s.peers {
			p.conn.Close()
		}
		s.mu.Unlock()
		s.server.Close()
	})
	c := burstConfig{UserAPI: s.server.URL, SocialAPI: s.server.URL, HistoryAPI: s.server.URL, WS: "ws" + strings.TrimPrefix(s.server.URL, "http") + "/ws", Origin: "http://localhost:3000", Prefix: "wsbench", Start: 1, Users: 2, SetupConcurrency: 2, TimeoutMs: 500, DrainSeconds: 1, PayloadBytes: 128, AuditPages: 10, Phases: []burstPhase{{"smoke", 4, 1}}}
	api := newAPI(time.Second)
	api.credentials = map[string]string{passwordEnvironment: "Test-password"}
	t.Cleanup(api.client.CloseIdleConnections)
	return s, c, api
}
func (s *burstMock) serve(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/im/messages/") {
		if s.auditError {
			w.WriteHeader(503)
			return
		}
		owner, _ := strconv.ParseInt(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer test-token-"), 10, 64)
		peer, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/im/messages/"), 10, 64)
		s.mu.Lock()
		rows := append([]serverMessage(nil), s.history...)
		s.mu.Unlock()
		filtered := []serverMessage{}
		for _, m := range rows {
			if (m.From == owner && m.To == peer || m.From == peer && m.To == owner) && (r.URL.Query().Get("beforeId") == "" || m.ID < r.URL.Query().Get("beforeId")) {
				filtered = append(filtered, m)
			}
		}
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].ID > filtered[j].ID })
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		more, next := len(filtered) > limit, ""
		if more {
			filtered = filtered[:limit]
			next = filtered[len(filtered)-1].ID
		}
		if s.truncate && limit != 1 {
			filtered = nil
			more, next = true, "000000000000000000000001"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"list": filtered, "hasMore": more, "nextCursor": next})
		return
	}
	if r.URL.Path != "/ws" {
		s.base.serve(w, r)
		return
	}
	protocols := websocket.Subprotocols(r)
	if len(protocols) != 2 {
		w.WriteHeader(401)
		return
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(protocols[1], "test-token-"), 10, 64)
	u := websocket.Upgrader{Subprotocols: []string{"baiyun"}, CheckOrigin: func(*http.Request) bool { return true }}
	conn, err := u.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	p := &mockPeer{conn: conn}
	s.mu.Lock()
	s.peers[id] = p
	s.mu.Unlock()
	for {
		var request struct {
			To      int64  `json:"toUserId"`
			Content string `json:"content"`
		}
		if conn.ReadJSON(&request) != nil {
			return
		}
		if s.disconnect {
			return
		}
		if s.kafkaSend != nil {
			s.kafkaSend(p, id, request.To, request.Content)
			continue
		}
		if s.delay > 0 {
			time.Sleep(s.delay)
		}
		if s.business {
			_ = p.write(map[string]string{"type": "error", "message": "sensitive database error must not appear in report"})
			continue
		}
		s.mu.Lock()
		frame := serverMessage{Type: "chat", ID: fmt.Sprintf("%024x", len(s.history)+1), From: id, To: request.To, Content: request.Content}
		s.history = append(s.history, frame)
		target := s.peers[request.To]
		s.mu.Unlock()
		if s.badID {
			frame.ID = "invalid"
		}
		if !s.omitReceive && target != nil {
			_ = target.write(frame)
			if s.duplicate {
				_ = target.write(frame)
			}
		}
		if !s.omitAck {
			frame.Delivery = "forwarded"
			_ = p.write(frame)
			if s.duplicate {
				_ = p.write(frame)
			}
		}
	}
}

func TestBurstNormalPhasesAndHistory(t *testing.T) {
	_, c, api := newBurstMock(t)
	c.Phases = []burstPhase{{"baseline", 4, 1}, {"burst", 8, 1}, {"recovery", 0, 1}}
	if err := validateBurst(c); err != nil {
		t.Fatal(err)
	}
	r := runBurst(context.Background(), c, api, "normal", nil)
	if r.Status != "passed" || r.Messages.Written != 12 || r.Messages.Received != 12 || r.Messages.Acknowledged != 12 || r.Audit.Matched != 12 || r.Audit.NotFound != 0 || r.Audit.Complete != 1 {
		t.Fatalf("%+v audit=%+v", r.Messages, r.Audit)
	}
	if r.Stages[0].Ack != 4 || r.Stages[1].Ack != 8 || r.Stages[2].Written != 0 || len(r.Points) < 2 {
		t.Fatalf("stages=%+v", r.Stages)
	}
	if r.Messages.PlannedMaxMessages != 12 || r.Messages.SendWindowSeconds < 3 || r.Messages.ActualWritesPerSecond <= 0 || r.Messages.TargetMessagesPerSecond != 4 {
		t.Fatalf("incorrect aggregate window/rate: %+v", r.Messages)
	}
}
func TestBurstSlowAckQuarantinesAndCountsOffered(t *testing.T) {
	s, c, api := newBurstMock(t)
	s.delay = 180 * time.Millisecond
	c.TimeoutMs = 100
	c.Phases = []burstPhase{{"burst", 30, 1}}
	r := runBurst(context.Background(), c, api, "slow", nil)
	stage := r.Stages[0]
	if r.Status != "failed" || stage.Offered != 30 || stage.AckTimeouts != 2 || stage.LateAck != 2 || stage.Written != 2 || stage.Busy != 28 || r.Audit.Matched != 2 {
		t.Fatalf("stage=%+v audit=%+v", stage, r.Audit)
	}
	if stage.Offered != stage.Written+stage.WriteErrors+stage.Busy+stage.GeneratorLate {
		t.Fatal("scheduled accounting mismatch")
	}
}
func TestBurstDeliveryFailures(t *testing.T) {
	for _, name := range []string{"omit_receive", "omit_ack", "business", "duplicate", "bad_id", "disconnect"} {
		t.Run(name, func(t *testing.T) {
			s, c, api := newBurstMock(t)
			c.Phases = []burstPhase{{"burst", 4, 1}}
			c.TimeoutMs = 100
			switch name {
			case "omit_receive":
				s.omitReceive = true
			case "omit_ack":
				s.omitAck = true
			case "business":
				s.business = true
			case "duplicate":
				s.duplicate = true
			case "bad_id":
				s.badID = true
			case "disconnect":
				s.disconnect = true
			}
			r := runBurst(context.Background(), c, api, name, nil)
			if r.Status != "failed" {
				t.Fatalf("should fail: %+v", r.Messages)
			}
			switch name {
			case "omit_receive":
				if r.Messages.MissingReceive == 0 || r.Audit.Matched == 0 {
					t.Fatal(r)
				}
			case "omit_ack":
				if r.Messages.AckTimeouts == 0 || r.Audit.UnackedPersisted == 0 {
					t.Fatal(r)
				}
			case "business":
				if r.Messages.BusinessErrors != 2 || r.Messages.Received != 0 {
					t.Fatal(r)
				}
			case "duplicate":
				if r.Messages.DuplicateAck == 0 || r.Messages.DuplicateReceive == 0 {
					t.Fatal(r)
				}
			case "bad_id":
				if r.Messages.InvalidFrames == 0 {
					t.Fatal(r)
				}
			case "disconnect":
				if r.Messages.Disconnects == 0 {
					t.Fatal(r)
				}
			}
			encoded, _ := json.Marshal(r)
			if strings.Contains(string(encoded), "sensitive database") {
				t.Fatal("raw error leaked")
			}
		})
	}
}
func TestBurstCancellationAndSetupFailure(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		s, c, api := newBurstMock(t)
		s.omitAck = true
		c.TimeoutMs = 1000
		c.Phases = []burstPhase{{"burst", 10, 10}}
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()
		started := time.Now()
		r := runBurst(ctx, c, api, "cancel", nil)
		if r.Status != "stopped" || time.Since(started) > 2*time.Second {
			t.Fatal(r.Status, time.Since(started))
		}
	})
	t.Run("login", func(t *testing.T) {
		_, c, api := newBurstMock(t)
		api.credentials[passwordEnvironment] = "wrong"
		r := runBurst(context.Background(), c, api, "login", nil)
		if r.Status != "failed" || r.Messages.Written != 0 || len(r.Failures) == 0 {
			t.Fatal(r)
		}
	})
	t.Run("friends", func(t *testing.T) {
		s, c, api := newBurstMock(t)
		s.base.friends = map[int64]map[int64]bool{}
		r := runBurst(context.Background(), c, api, "friends", nil)
		if r.Status != "failed" || r.Messages.Written != 0 {
			t.Fatal(r)
		}
	})
	t.Run("prepare_friends", func(t *testing.T) {
		s, c, api := newBurstMock(t)
		s.base.friends = map[int64]map[int64]bool{}
		c.EnsureFriends = true
		r := runBurst(context.Background(), c, api, "friends", nil)
		if r.Status != "passed" {
			t.Fatal(r)
		}
	})
}
func TestBurstAuditIncompleteIsNotLoss(t *testing.T) {
	s, c, api := newBurstMock(t)
	s.truncate = true
	c.AuditPages = 1
	r := runBurst(context.Background(), c, api, "truncated", nil)
	if r.Status != "failed" || r.Audit.Errors != 1 || r.Audit.Unresolved != 4 || r.Audit.NotFound != 0 || r.Audit.AckNotFound != 0 {
		t.Fatal(r.Audit)
	}
}
func TestBurstValidation(t *testing.T) {
	_, base, _ := newBurstMock(t)
	for _, mutate := range []func(*burstConfig){func(c *burstConfig) { c.Users = 3 }, func(c *burstConfig) { c.Users = 0 }, func(c *burstConfig) { c.Prefix = "../x" }, func(c *burstConfig) { c.UserAPI = "http://user:secret@example.org" }, func(c *burstConfig) { c.WS = "ws://example.org/ws?token=secret" }, func(c *burstConfig) { c.TimeoutMs = 0 }, func(c *burstConfig) { c.PayloadBytes = 5000 }, func(c *burstConfig) { c.AuditPages = 101 }, func(c *burstConfig) { c.Phases = []burstPhase{{"x", 10000, 600}} }, func(c *burstConfig) { c.Phases = []burstPhase{{"x", 0, 10}} }} {
		c := base
		mutate(&c)
		if validateBurst(c) == nil {
			t.Fatal("accepted invalid config", c)
		}
	}
}

func TestBurst300000BudgetAndTimeBounds(t *testing.T) {
	_, base, _ := newBurstMock(t)
	for _, tc := range []struct {
		name   string
		phases []burstPhase
		valid  bool
	}{
		{"legacy_budget", []burstPhase{{"steady", 2000, 100}}, true},
		{"3000_for_100", []burstPhase{{"steady", 3000, 100}}, true},
		{"one_over_across_phases", []burstPhase{{"steady", 3000, 100}, {"extra", 1, 1}}, false},
		{"max_window", []burstPhase{{"one", 250, 600}, {"two", 250, 600}}, true},
		{"window_over", []burstPhase{{"one", 250, 600}, {"two", 250, 600}, {"idle", 0, 1}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			c.Phases = tc.phases
			if err := validateBurst(c); (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

func TestBurstAuditPaginationAndMissingEvidence(t *testing.T) {
	for _, mode := range []string{"pages", "missing", "id_mismatch", "query_error"} {
		t.Run(mode, func(t *testing.T) {
			_, c, api := newBurstMock(t)
			b := &burstMeter{report: burstReport{RunID: "audit"}, m: newMeasurements(), items: map[string]*burstItem{}}
			keys := []string{"burst:audit:1:1:", "burst:audit:2:1:"}
			for i, key := range keys {
				item := b.m.begin(key, int64(i+1), int64(2-i))
				b.m.writeResult(key, nil)
				item.ackAt = time.Now()
				item.ackID = fmt.Sprintf("%024x", i+1)
			}
			calls := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Query().Get("limit") != "50" {
					t.Error("wrong real API limit")
				}
				if mode == "query_error" {
					w.WriteHeader(503)
					return
				}
				if mode == "missing" {
					_ = json.NewEncoder(w).Encode(map[string]any{"list": []any{}, "hasMore": false})
					return
				}
				i := 1
				if r.URL.Query().Get("beforeId") != "" {
					i = 0
				}
				id := fmt.Sprintf("%024x", i+1)
				if mode == "id_mismatch" {
					id = fmt.Sprintf("%024x", i+100)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"list": []serverMessage{{ID: id, From: int64(i + 1), To: int64(2 - i), Content: keys[i]}}, "hasMore": i == 1, "nextCursor": id})
			}))
			defer s.Close()
			c.HistoryAPI = s.URL
			a := auditBurst(context.Background(), c, api, []login{{ID: 1}, {ID: 2}}, b)
			switch mode {
			case "pages":
				if a.Matched != 2 || a.Complete != 1 || calls != 2 {
					t.Fatal(a, calls)
				}
			case "missing":
				if a.NotFound != 2 || a.AckNotFound != 2 || a.Unresolved != 0 {
					t.Fatal(a)
				}
			case "id_mismatch":
				if a.IDMismatches != 2 {
					t.Fatal(a)
				}
			case "query_error":
				if a.Errors != 1 || a.Unresolved != 2 || a.NotFound != 0 {
					t.Fatal(a)
				}
			}
		})
	}
}
