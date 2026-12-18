package logic

import (
	"context"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type IssueLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewIssueLogic(ctx context.Context, svcCtx *svc.ServiceContext) *IssueLogic {
	return &IssueLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *IssueLogic) Issue(in *promotion.IssueRequest) (*promotion.Result, error) {
	if err := authorize(l.ctx, l.svcCtx, in.ActorId, true); err != nil {
		return nil, err
	}
	if err := validateIssue(in); err != nil {
		return nil, err
	}
	return result(l.svcCtx.Store.Issue(l.ctx, in))
}
