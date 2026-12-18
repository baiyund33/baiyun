package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

// 范围是发压前最新ID之后的记录，不代表整个会话的永久完整性。
type burstAuditRange struct {
	UserID     int64  `json:"userId"`
	PeerID     int64  `json:"peerId"`
	AfterID    string `json:"afterId,omitempty"`
	CapturedAt string `json:"capturedAt"`
}

type burstHistoryPage struct {
	List []serverMessage `json:"list"`
	Next string          `json:"nextCursor"`
	More bool            `json:"hasMore"`
}

func burstHistory(ctx context.Context, c burstConfig, api *apiClient, owner login, peer int64, cursor string, limit int) (burstHistoryPage, error) {
	path := fmt.Sprintf("/api/im/messages/%d?limit=%d", peer, limit)
	if cursor != "" {
		path += "&beforeId=" + url.QueryEscape(cursor)
	}
	var page burstHistoryPage
	if err := api.call(ctx, "GET", c.HistoryAPI, path, owner.Token, nil, &page); err != nil {
		return page, errors.New("历史查询失败")
	}
	if len(page.List) > limit || (page.More && len(page.List) == 0) {
		return page, errors.New("历史分页响应无效")
	}
	previous := strings.ToLower(cursor)
	for i := range page.List {
		m := &page.List[i]
		m.ID = strings.ToLower(m.ID)
		if !validMessageID(m.ID) || (previous != "" && m.ID >= previous) ||
			!((m.From == owner.ID && m.To == peer) || (m.From == peer && m.To == owner.ID)) {
			return page, errors.New("历史消息ID、顺序或会话不符")
		}
		previous = m.ID
	}
	if page.More {
		page.Next = strings.ToLower(page.Next)
		if page.Next != previous {
			return page, errors.New("历史分页游标不符")
		}
	}
	return page, nil
}

// 在任何本轮发送之前取边界；失败即终止准备，不能无边界假称范围完成。
func captureBurstAuditBounds(ctx context.Context, c burstConfig, api *apiClient, ids []login) (map[int64]burstAuditRange, error) {
	bounds := make(map[int64]burstAuditRange, len(ids)/2)
	var mu sync.Mutex
	err := runSetupWorkers(ctx, len(ids)/2, min(c.SetupConcurrency, 10), 0, func(jobCtx context.Context, pair int) error {
		a, z := ids[2*pair], ids[2*pair+1]
		page, err := burstHistory(jobCtx, c, api, a, z.ID, "", 1)
		if err != nil {
			return err
		}
		bound := burstAuditRange{UserID: a.ID, PeerID: z.ID, CapturedAt: time.Now().UTC().Format(time.RFC3339Nano)}
		if len(page.List) != 0 {
			bound.AfterID = page.List[0].ID
		}
		mu.Lock()
		bounds[a.ID] = bound
		mu.Unlock()
		return nil
	})
	return bounds, err
}

// 不能在“已找到全部预期消息”时提前停止：其余页仍可能藏有重复记录。
func auditBurst(ctx context.Context, c burstConfig, api *apiClient, ids []login, b *burstMeter) burstAudit {
	result := burstAudit{Enabled: true, Scope: "full-history"}
	if b.auditBounds != nil {
		result.Scope = "after-preflight-id"
	}
	runPrefix := "burst:" + b.report.RunID + ":"
	// 一次复制后释放锁，分组和后续查询放到锁外，避免阻塞晚到帧。
	type auditObservation struct {
		key   string
		value observation
	}
	b.m.mu.Lock()
	observed := make([]auditObservation, 0, len(b.m.items))
	for key, v := range b.m.items {
		if v.written {
			observed = append(observed, auditObservation{key, *v})
		}
	}
	b.m.mu.Unlock()
	bySender := make(map[int64]map[string]observation, len(ids))
	for _, item := range observed {
		if bySender[item.value.from] == nil {
			bySender[item.value.from] = map[string]observation{}
		}
		bySender[item.value.from][item.key] = item.value
	}
	for i := 0; i < len(ids); i += 2 {
		if ctx.Err() != nil {
			result.Errors++
			break
		}
		result.Conversations++
		a, z := ids[i], ids[i+1]
		expected := map[string]observation{}
		for _, from := range []int64{a.ID, z.ID} {
			for key, v := range bySender[from] {
				expected[key] = v
			}
		}
		bound, bounded := b.auditBounds[a.ID]
		errored := b.auditBounds != nil && (!bounded || bound.UserID != a.ID || bound.PeerID != z.ID)
		if bounded {
			result.Ranges = append(result.Ranges, bound)
			// ObjectID排序是现有分页契约；观察到新消息落在旧边界内不能假通过。
			for _, v := range expected {
				for _, id := range []string{v.ackID, v.receiveID, v.publishID} {
					if id != "" && (!validMessageID(id) || strings.ToLower(id) <= bound.AfterID) {
						errored = true
					}
				}
			}
		}
		if errored {
			result.Errors++
		}
		counts := map[string]int{}
		cursor, complete := "", false
		for page := 0; !errored && page < c.AuditPages; page++ {
			response, err := burstHistory(ctx, c, api, a, z.ID, cursor, 50)
			result.PagesScanned++
			if err != nil {
				errored = true
				result.Errors++
				break
			}
			for _, message := range response.List {
				result.RecordsScanned++
				if bounded && bound.AfterID != "" && message.ID <= bound.AfterID {
					complete = true
					result.BoundaryReached++
					break
				}
				if !strings.HasPrefix(message.Content, runPrefix) {
					continue
				}
				if v, ok := expected[message.Content]; ok {
					if message.From != v.from || message.To != v.to {
						result.IDMismatches++
						continue
					}
					counts[message.Content]++
					if (v.ackID != "" && !strings.EqualFold(v.ackID, message.ID)) ||
						(v.receiveID != "" && !strings.EqualFold(v.receiveID, message.ID)) ||
						(v.publishID != "" && !strings.EqualFold(v.publishID, message.ID)) {
						result.IDMismatches++
					}
				}
			}
			if complete || !response.More {
				complete = true
				break
			}
			cursor = response.Next
		}
		if complete {
			result.Complete++
		} else if !errored {
			result.Truncated++
		}
		for key, v := range expected {
			n := counts[key]
			if n > 0 {
				result.Matched++
				if n > 1 {
					result.Duplicates += n - 1
				}
				if v.ackAt.IsZero() {
					result.UnackedPersisted++
				}
			} else if complete {
				result.NotFound++
				if !v.ackAt.IsZero() {
					result.AckNotFound++
				}
			} else {
				result.Unresolved++
			}
		}
	}
	return result
}
