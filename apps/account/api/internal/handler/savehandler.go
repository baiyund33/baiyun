// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package handler

import (
	"baiyun/pkg/apierror"
	"net/http"

	"baiyun/apps/account/api/internal/logic"
	"baiyun/apps/account/api/internal/svc"
	"baiyun/apps/account/api/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func saveHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.SaveReq
		if err := httpx.Parse(r, &req); err != nil {
			apierror.BadRequest(w)
			return
		}

		l := logic.NewSaveLogic(r.Context(), svcCtx)
		resp, err := l.Save(&req)
		if err != nil {
			apierror.Write(w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
