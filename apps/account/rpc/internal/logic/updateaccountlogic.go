package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdateAccountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateAccountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateAccountLogic {
	return &UpdateAccountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *UpdateAccountLogic) UpdateAccount(in *account.UpdateRequest) (*account.CreateAccountResponse, error) {
	if in.Id <= 0 || (in.Status != 0 && in.Status != 1) {
		return nil, invalid()
	}
	return write(l.ctx, l.svcCtx, in.Id, in.Item, in.Status)
}
