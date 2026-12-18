package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type RemoveAccountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRemoveAccountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RemoveAccountLogic {
	return &RemoveAccountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *RemoveAccountLogic) RemoveAccount(in *account.Action) (*account.CreateAccountResponse, error) {
	if in.Id <= 0 {
		return nil, invalid()
	}
	if err := checkUser(l.ctx, l.svcCtx, in.UserId); err != nil {
		return nil, err
	}
	return result(in.Id, l.svcCtx.Store.Remove(l.ctx, in.Id, in.UserId))
}
