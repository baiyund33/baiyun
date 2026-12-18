// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	pb "baiyun/apps/promotion/rpc/promotion"

	"baiyun/apps/promotion/api/internal/svc"
	"baiyun/apps/promotion/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type PauseLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewPauseLogic(ctx context.Context, svcCtx *svc.ServiceContext) *PauseLogic {
	return &PauseLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *PauseLogic) Pause(req *types.IdReq) (resp *types.Result, err error) {
	uid, e := actor(l.ctx)
	if e != nil {
		return nil, e
	}
	return result(l.svcCtx.Promotion.Pause(l.ctx, &pb.Action{ActorId: uid, Id: req.Id}))
}
