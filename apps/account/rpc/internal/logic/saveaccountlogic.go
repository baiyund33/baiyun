package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type SaveAccountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSaveAccountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SaveAccountLogic {
	return &SaveAccountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SaveAccountLogic) SaveAccount(in *account.Action) (*account.CreateAccountResponse, error) {
	if in.Id <= 0 {
		return nil, invalid()
	}
	if err := checkUser(l.ctx, l.svcCtx, in.UserId); err != nil {
		return nil, err
	}
	return result(in.Id, l.svcCtx.Store.Save(l.ctx, in.Id, in.UserId, in.Saved))
}
