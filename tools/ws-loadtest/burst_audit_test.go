package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBurstAuditStopsAtPreflightBoundaryWithLargeOldHistory(t *testing.T) {
	s, c, api := newBurstMock(t)
	for i := 1; i <= 6000; i++ {
		s.history = append(s.history, serverMessage{ID: fmt.Sprintf("%024x", i), From: 1, To: 2, Content: "previous-run"})
	}
	c.AuditPages = 1
	r := runBurst(context.Background(), c, api, "bounded", nil)
	if r.Status != "passed" || r.Audit.Scope != "after-preflight-id" || r.Audit.Matched != 4 ||
		r.Audit.Complete != 1 || r.Audit.Truncated != 0 || r.Audit.BoundaryReached != 1 ||
		r.Audit.PagesScanned != 1 || r.Audit.RecordsScanned != 5 || len(r.Audit.Ranges) != 1 ||
		r.Audit.Ranges[0].AfterID != fmt.Sprintf("%024x", 6000) {
		t.Fatalf("status=%s audit=%+v", r.Status, r.Audit)
	}
}

func TestBurstAuditPreflightFailurePreventsSending(t *testing.T) {
	s, c, api := newBurstMock(t)
	s.auditError = true
	r := runBurst(context.Background(), c, api, "baseline-error", nil)
	if r.Status != "failed" || r.Messages.Written != 0 || r.Audit.Errors != 1 || r.Error == "" {
		t.Fatalf("%+v", r)
	}
}

func TestBurstAuditRangeEvidenceAndPagination(t *testing.T) {
	for _, mode := range []string{"normal", "duplicate-later-page", "missing", "truncated", "query-error", "bad-cursor", "ascending", "bad-id", "wrong-peer", "new-id-before-bound", "missing-bound", "empty-baseline"} {
		t.Run(mode, func(t *testing.T) {
			_, c, api := newBurstMock(t)
			ids := []login{{ID: 1}, {ID: 2}}
			bound := fmt.Sprintf("%024x", 100)
			b := &burstMeter{report: burstReport{RunID: "range"}, m: newMeasurements(),
				auditBounds: map[int64]burstAuditRange{1: {UserID: 1, PeerID: 2, AfterID: bound, CapturedAt: "preflight"}}}
			keys := []string{"burst:range:1:1:", "burst:range:2:1:"}
			row := func(n, key int) serverMessage {
				return serverMessage{ID: fmt.Sprintf("%024x", n), From: int64(key + 1), To: int64(2 - key), Content: keys[key]}
			}
			for i, key := range keys {
				v := b.m.begin(key, int64(i+1), int64(2-i))
				b.m.writeResult(key, nil)
				v.ackAt, v.ackID = time.Now(), fmt.Sprintf("%024x", 200+i*100)
			}
			if mode == "new-id-before-bound" {
				b.auditBounds[1] = burstAuditRange{UserID: 1, PeerID: 2, AfterID: fmt.Sprintf("%024x", 400)}
			}
			if mode == "missing-bound" {
				delete(b.auditBounds, 1)
			}
			if mode == "empty-baseline" {
				b.auditBounds[1] = burstAuditRange{UserID: 1, PeerID: 2}
			}
			calls := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				page := burstHistoryPage{List: []serverMessage{row(300, 1), row(200, 0)}, More: true, Next: fmt.Sprintf("%024x", 200)}
				if r.URL.Query().Get("beforeId") != "" {
					if mode == "query-error" {
						w.WriteHeader(503)
						return
					}
					page = burstHistoryPage{List: []serverMessage{{ID: bound, From: 1, To: 2, Content: "old"}}, More: true, Next: bound}
					if mode == "duplicate-later-page" {
						page.List = append([]serverMessage{row(150, 0)}, page.List...)
					}
					if mode == "empty-baseline" {
						page = burstHistoryPage{}
					}
				} else {
					switch mode {
					case "missing":
						page.List = page.List[:1]
						page.Next = page.List[0].ID
					case "bad-cursor":
						page.Next = ""
					case "ascending":
						page.List[0], page.List[1] = page.List[1], page.List[0]
					case "bad-id":
						page.List[0].ID = "bad"
					case "wrong-peer":
						page.List[0].To = 99
					}
				}
				_ = json.NewEncoder(w).Encode(page)
			}))
			defer s.Close()
			c.HistoryAPI = s.URL
			if mode == "truncated" {
				c.AuditPages = 1
			}
			a := auditBurst(context.Background(), c, api, ids, b)
			switch mode {
			case "normal", "empty-baseline":
				if a.Complete != 1 || a.Matched != 2 || a.Errors != 0 || a.Truncated != 0 || calls != 2 {
					t.Fatal(a, calls)
				}
			case "duplicate-later-page":
				if a.Complete != 1 || a.Duplicates != 1 || a.IDMismatches != 1 || calls != 2 {
					t.Fatal(a, calls)
				}
			case "missing":
				if a.Complete != 1 || a.NotFound != 1 || a.AckNotFound != 1 || a.Unresolved != 0 {
					t.Fatal(a)
				}
			case "truncated":
				// 全部ID已找到也不能跳过剩余范围的重复核验。
				if a.Truncated != 1 || a.Complete != 0 || a.Matched != 2 || !(burstReport{Audit: a}).hasFailures() {
					t.Fatal(a)
				}
			default:
				if a.Errors != 1 || a.Complete != 0 || a.NotFound != 0 || !(burstReport{Audit: a}).hasFailures() {
					t.Fatal(a)
				}
			}
		})
	}
}
