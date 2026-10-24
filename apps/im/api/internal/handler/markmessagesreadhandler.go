// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package handler

import (
	"net/http"

	"baiyun/apps/im/api/internal/logic"
	"baiyun/apps/im/api/internal/svc"
	"baiyun/apps/im/api/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func markMessagesReadHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.MarkMessagesReadReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}

		l := logic.NewMarkMessagesReadLogic(r.Context(), svcCtx)
		resp, err := l.MarkMessagesRead(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
