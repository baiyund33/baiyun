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

type SaveLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSaveLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SaveLogic {
	return &SaveLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SaveLogic) Save(req *types.SaveReq) (resp *types.Result, err error) {
	uid, e := viewer(l.ctx)
	if e != nil {
		return nil, e
	}
	return result(l.svcCtx.Account.SaveAccount(l.ctx, &pb.Action{Id: req.BizId, UserId: uid, Saved: req.Saved}))
}
