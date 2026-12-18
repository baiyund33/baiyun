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

func favoritesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.Query
		if err := httpx.Parse(r, &req); err != nil {
			apierror.BadRequest(w)
			return
		}

		l := logic.NewFavoritesLogic(r.Context(), svcCtx)
		resp, err := l.Favorites(&req)
		if err != nil {
			apierror.Write(w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
