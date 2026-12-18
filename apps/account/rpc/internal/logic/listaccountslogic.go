package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListAccountsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListAccountsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListAccountsLogic {
	return &ListAccountsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ListAccountsLogic) ListAccounts(in *account.ListAccountsRequest) (*account.ListAccountsResponse, error) {
	if !validQuery(in) {
		return nil, invalid()
	}
	out, err := l.svcCtx.Store.List(l.ctx, in)
	if err != nil {
		return nil, dbError(err)
	}
	if err = sellers(l.ctx, l.svcCtx, out.List); err != nil {
		return nil, err
	}
	return out, nil
}
