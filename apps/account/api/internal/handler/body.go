package handler

import (
	"baiyun/apps/account/api/internal/types"
	"encoding/json"
	"errors"
	"github.com/zeromicro/go-zero/rest/httpx"
	"io"
	"net/http"
)

// 保留金额原始十进制文本，同时接受旧页面的数字和新页面的字符串。
func parseItem(r *http.Request, dst *types.PublishReq, edit *types.EditReq) error {
	var body struct {
		types.PublishReq
		Price  json.Number `json:"price"`
		Status *int32      `json:"status"`
	}
	d := json.NewDecoder(r.Body)
	if err := d.Decode(&body); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("invalid body")
	}
	*dst = body.PublishReq
	dst.Price = body.Price.String()
	if edit != nil {
		if body.Status == nil {
			return errors.New("missing status")
		}
		edit.Status = *body.Status
		var path types.IdReq
		if err := httpx.ParsePath(r, &path); err != nil {
			return err
		}
		edit.Id = path.Id
	}
	return nil
}
