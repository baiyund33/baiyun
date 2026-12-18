package logic

import (
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"baiyun/apps/account/rpc/models"
)

func inquiryResult[T any](out *T, err error) (*T, error) {
	if errors.Is(err, models.ErrInquiryRate) {
		return nil, status.Error(codes.ResourceExhausted, "咨询发送过快，请稍后再试")
	}
	if err != nil {
		return nil, dbError(err)
	}
	return out, nil
}

func validTarget(thread, product int64) bool {
	return thread > 0 && product == 0 || thread == 0 && product > 0
}
