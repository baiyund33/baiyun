// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package handler

import (
	"net/http"

	"baiyun/pkg/apierror"

	"github.com/zeromicro/go-zero/rest/httpx"

	"baiyun/apps/account/api/internal/logic"
	"baiyun/apps/account/api/internal/svc"
	"baiyun/apps/account/api/internal/types"
)

func blockHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.BlockReq
		if err := httpx.Parse(r, &req); err != nil {
			apierror.BadRequest(w)
			return
		}

		l := logic.NewBlockLogic(r.Context(), svcCtx)
		resp, err := l.Block(&req)
		if err != nil {
			apierror.Write(w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
