// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package handler

import (
	"net/http"

	"baiyun/pkg/apierror"

	"github.com/zeromicro/go-zero/rest/httpx"

	"baiyun/apps/promotion/api/internal/logic"
	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"
)

func checkCodeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var req types.ExchangeReq
		if err := httpx.Parse(r, &req); err != nil {
			apierror.BadRequest(w)
			return
		}

		l := logic.NewCheckCodeLogic(r.Context(), svcCtx)
		resp, err := l.CheckCode(&req)
		if err != nil {
			apierror.Write(w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
