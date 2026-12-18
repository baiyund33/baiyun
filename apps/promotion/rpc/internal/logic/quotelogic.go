package logic

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/account/rpc/accountclient"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/promotion"

	"github.com/zeromicro/go-zero/core/logx"
)

type QuoteLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewQuoteLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QuoteLogic {
	return &QuoteLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *QuoteLogic) Quote(in *promotion.QuoteRequest) (*promotion.QuoteResponse, error) {
	if err := authorize(l.ctx, l.svcCtx, in.ActorId, false); err != nil {
		return nil, err
	}
	if in.AccountId < 1 || len(in.UserCouponIds) > 2 {
		return nil, invalid("请选择商品和最多两张不同活动的券")
	}
	for _, id := range in.UserCouponIds {
		if id <= 0 {
			return nil, invalid("用户券 ID 无效")
		}
	}
	v, err := l.svcCtx.Accounts.GetAccount(l.ctx, &accountclient.GetAccountRequest{Id: in.AccountId})
	if status.Code(err) == codes.NotFound {
		return nil, status.Error(codes.NotFound, "商品不存在或已下架")
	}
	a := v.GetAccount()
	if err != nil || a.GetId() != in.AccountId || a.GetPriceFen() <= 0 || a.GetPriceFen() > 99999999999 || a.GetStatus() != 1 {
		return nil, status.Error(codes.Unavailable, "无法确认商品价格")
	}
	items, err := l.svcCtx.Store.Eligible(l.ctx, in, a.GameCategory)
	if err != nil {
		return nil, dbErr(err)
	}
	return quote(in, a.PriceFen, items)
}
