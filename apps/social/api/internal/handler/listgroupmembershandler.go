// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package handler

import (
	"baiyun/pkg/apierror"
	"net/http"

	"baiyun/apps/social/api/internal/logic"
	"baiyun/apps/social/api/internal/svc"
	"baiyun/apps/social/api/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func listGroupMembersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GroupActorReq
		if err := httpx.Parse(r, &req); err != nil {
			apierror.BadRequest(w)
			return
		}

		l := logic.NewListGroupMembersLogic(r.Context(), svcCtx)
		resp, err := l.ListGroupMembers(&req)
		if err != nil {
			apierror.Write(w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
