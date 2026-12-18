// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	pb "baiyun/apps/account/rpc/account"

	"baiyun/apps/account/api/internal/svc"
	"baiyun/apps/account/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SavedLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSavedLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SavedLogic {
	return &SavedLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SavedLogic) Saved(req *types.SavedQuery) (resp []int64, err error) {
	uid, e := viewer(l.ctx)
	if e != nil {
		return nil, e
	}
	ids, e := savedIDs(req.BizIds)
	if e != nil {
		return nil, e
	}
	v, e := l.svcCtx.Account.SavedIDs(l.ctx, &pb.SavedQuery{UserId: uid, Ids: ids})
	if e != nil {
		return nil, e
	}
	return append([]int64{}, v.Ids...), nil
}
