// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package handler

import (
	"baiyun/pkg/apierror"
	"net/http"

	"baiyun/apps/im/api/internal/logic"
	"baiyun/apps/im/api/internal/svc"
	"baiyun/apps/im/api/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func listGroupHistoryHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.ListGroupHistoryReq
		if err := httpx.Parse(r, &req); err != nil {
			apierror.BadRequest(w)
			return
		}

		l := logic.NewListGroupHistoryLogic(r.Context(), svcCtx)
		resp, err := l.ListGroupHistory(&req)
		if err != nil {
			apierror.Write(w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
