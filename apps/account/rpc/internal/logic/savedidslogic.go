package logic

import (
	"context"

	"baiyun/apps/account/rpc/account"
	"baiyun/apps/account/rpc/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

type SavedIDsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSavedIDsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SavedIDsLogic {
	return &SavedIDsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *SavedIDsLogic) SavedIDs(in *account.SavedQuery) (*account.SavedResult, error) {
	if in.UserId <= 0 || len(in.Ids) < 1 || len(in.Ids) > 100 {
		return nil, invalid()
	}
	for _, id := range in.Ids {
		if id <= 0 {
			return nil, invalid()
		}
	}
	ids, err := l.svcCtx.Store.Saved(l.ctx, in.UserId, in.Ids)
	if err != nil {
		return nil, dbError(err)
	}
	return &account.SavedResult{Ids: ids}, nil
}
