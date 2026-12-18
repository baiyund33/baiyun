package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/promotion/rpc/internal/svc"
	"baiyun/apps/promotion/rpc/models"
	pb "baiyun/apps/promotion/rpc/promotion"
	"baiyun/apps/user/rpc/userclient"
)

func invalid(msg string) error { return status.Error(codes.InvalidArgument, msg) }

func authorize(ctx context.Context, s *svc.ServiceContext, id int64, admin bool) error {
	if id <= 0 {
		return status.Error(codes.Unauthenticated, "请先登录")
	}
	if admin && !s.Admins[id] {
		return status.Error(codes.PermissionDenied, "需要营销管理权限")
	}
	user, e := s.Users.GetUser(ctx, &userclient.GetUserRequest{Id: id})
	if status.Code(e) == codes.NotFound {
		return status.Error(codes.Unauthenticated, "用户不存在")
	}
	if e != nil || user.GetId() != id {
		return status.Error(codes.Unavailable, "用户服务暂不可用")
	}
	return nil
}

func dbErr(err error) error {
	switch err {
	case nil:
		return nil
	case models.ErrStock, models.ErrLimit, models.ErrState, models.ErrClosed, models.ErrCode, models.ErrChannel:
		return status.Error(codes.FailedPrecondition, err.Error())
	}
	if errors.Is(err, sql.ErrNoRows) {
		return status.Error(codes.NotFound, "未找到对应的优惠券或兑换批次")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, "请求超时，请先核对券包")
	}
	return status.Error(codes.Internal, "营销数据操作失败")
}

func result(id int64, e error) (*pb.Result, error) {
	if e != nil {
		return nil, dbErr(e)
	}
	return &pb.Result{Id: id}, nil
}

func validate(c *pb.Coupon) error {
	if c == nil || c.Id < 0 {
		return invalid("活动参数无效")
	}
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" || utf8.RuneCountInString(c.Name) > 80 || strings.ContainsRune(c.Name, 0) {
		return invalid("名称须为 1 至 80 字")
	}
	if c.TotalNum < 1 || c.TotalNum > 1000000 || c.UserLimit < 1 || c.UserLimit > c.TotalNum {
		return invalid("请检查总量和每人限领数量")
	}
	if c.ObtainWay != 1 && c.ObtainWay != 2 {
		return invalid("无效的领取方式")
	}
	const maxFen = 99999999999
	if c.DiscountValue < 1 || c.DiscountValue > maxFen || c.ThresholdAmount < 0 || c.ThresholdAmount > maxFen || c.MaxDiscountAmount < 0 || c.MaxDiscountAmount > maxFen {
		return invalid("优惠金额超出范围")
	}
	switch c.DiscountType {
	case 1, 4:
		if c.ThresholdAmount == 0 || c.DiscountValue > c.ThresholdAmount {
			return invalid("满减门槛必须为正且不小于减免金额")
		}
	case 2:
		if c.DiscountValue >= 100 {
			return invalid("折扣比例应为 1 至 99，80 表示八折")
		}
	case 3:
		if c.ThresholdAmount != 0 {
			return invalid("无门槛券的门槛应为零")
		}
	default:
		return invalid("未知券型")
	}
	if len(c.Scopes) > 50 {
		return invalid("分类最多 50 个")
	}
	seen := map[string]bool{}
	for i, raw := range c.Scopes {
		v := strings.TrimSpace(raw)
		if v == "" || utf8.RuneCountInString(v) > 64 || strings.ContainsRune(v, 0) || seen[v] {
			return invalid("分类为空、重复或过长")
		}
		c.Scopes[i] = v
		seen[v] = true
	}
	return nil
}

func validateIssue(r *pb.IssueRequest) error {
	if r.Id <= 0 {
		return invalid("优惠券 ID 无效")
	}
	if r.IssueEndTime == 0 && r.IssueBeginTime == 0 && r.TermDays == 0 && r.TermBeginTime == 0 && r.TermEndTime == 0 {
		return nil
	}
	const last = 253402300799
	if r.IssueBeginTime < 0 || r.IssueEndTime <= r.IssueBeginTime || r.IssueEndTime > last {
		return invalid("请检查发放起止时间")
	}
	relative := r.TermDays >= 1 && r.TermDays <= 3650 && r.TermBeginTime == 0 && r.TermEndTime == 0
	fixed := r.TermDays == 0 && r.TermBeginTime > 0 && r.TermEndTime > r.TermBeginTime && r.TermEndTime >= r.IssueEndTime && r.TermEndTime <= last
	if !relative && !fixed {
		return invalid("请选择有效天数或固定有效期，截止时间不得早于发放结束")
	}
	return nil
}

func validPage(r *pb.PageRequest) bool {
	return r.PageNo > 0 && r.PageSize >= 1 && r.PageSize <= 100 && r.CouponId >= 0
}
