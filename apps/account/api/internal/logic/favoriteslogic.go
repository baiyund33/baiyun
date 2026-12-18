// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package logic

import (
	"context"

	"baiyun/apps/account/api/internal/svc"
	"baiyun/apps/account/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type FavoritesLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewFavoritesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FavoritesLogic {
	return &FavoritesLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *FavoritesLogic) Favorites(req *types.Query) (resp []types.Item, err error) {
	uid, e := viewer(l.ctx)
	if e != nil {
		return nil, e
	}
	p, e := list(l.ctx, l.svcCtx, req, 0, uid)
	if e != nil {
		return nil, e
	}
	return p.List, nil
}
