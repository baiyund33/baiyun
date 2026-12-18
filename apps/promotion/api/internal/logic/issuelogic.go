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

type IssueLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewIssueLogic(ctx context.Context, svcCtx *svc.ServiceContext) *IssueLogic {
	return &IssueLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *IssueLogic) Issue(req *types.IssueReq) (resp *types.Result, err error) {
	uid, e := actor(l.ctx)
	if e != nil {
		return nil, e
	}
	return result(l.svcCtx.Promotion.Issue(l.ctx, &pb.IssueRequest{ActorId: uid, Id: req.Id, IssueBeginTime: req.IssueBeginTime,
		IssueEndTime:  req.IssueEndTime,
		TermDays:      req.TermDays,
		TermBeginTime: req.TermBeginTime,
		TermEndTime:   req.TermEndTime}))
}
