package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetAccountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetAccountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAccountLogic {
	return &GetAccountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetAccountLogic) GetAccount(in *account.GetAccountRequest) (*account.GetAccountResponse, error) {
	if in.Id <= 0 {
		return nil, invalid()
	}
	a, err := l.svcCtx.Store.Get(l.ctx, in.Id)
	if err != nil {
		return nil, dbError(err)
	}
	if err = sellers(l.ctx, l.svcCtx, []*account.AccountInfo{a}); err != nil {
		return nil, err
	}
	return &account.GetAccountResponse{Account: a}, nil
}
