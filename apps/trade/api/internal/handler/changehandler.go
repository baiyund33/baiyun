// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package handler

import (
	"net/http"

	"baiyun/pkg/apierror"

	"github.com/zeromicro/go-zero/rest/httpx"

	"baiyun/apps/trade/api/internal/logic"
	"baiyun/apps/trade/api/internal/svc"
	"baiyun/apps/trade/api/internal/types"
)

func changeHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var req types.ChangeReq
		if err := httpx.Parse(r, &req); err != nil {
			apierror.BadRequest(w)
			return
		}

		l := logic.NewChangeLogic(r.Context(), svcCtx)
		resp, err := l.Change(&req)
		if err != nil {
			apierror.Write(w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
