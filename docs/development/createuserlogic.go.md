# 创建用户逻辑教学示例

以下是历史学习示例，实际实现以 `apps/user/rpc/internal/logic/createuserlogic.go` 为准。

```go
package logic

import (
	"baiyun/apps/user/rpc/models"
	"context"

	"baiyun/apps/user/rpc/internal/svc"
	"baiyun/apps/user/rpc/user"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreateUserLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateUserLogic {
	return &CreateUserLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CreateUserLogic) CreateUser(in *user.CreateUserRequest) (*user.CreateUserResponse, error) {
	result, err := l.svcCtx.UserModel.Insert(l.ctx, &models.User{
		Name:  in.Name,
		Phone: in.Phone,
	})
	if err != nil {
		return nil, err
	}
	id, err := result.LastInsertId()
	return &user.CreateUserResponse{
		Id: id,
	}, nil
}
```
