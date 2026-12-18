package models

import (
	"context"
	"database/sql"
	"encoding/json"

	"baiyun/apps/account/rpc/account"
)

type Store struct{ DB *sql.DB }

// 亮点和图片有序保存在同一行，发布或编辑只需一次原子写入。
func (s *Store) Write(ctx context.Context, id int64, a *account.CreateAccountRequest, state int32) (int64, error) {
	images, _ := json.Marshal(append([]string{}, a.Screenshots...))
	brights, _ := json.Marshal(a.Brights)
	args := []any{a.SellerId, a.GameCategory, a.AccountDesc, a.PriceFen, string(images), string(brights)}
	q := `INSERT INTO market_account(seller_id,game_category,account_desc,price_fen,screenshots,brights)
 VALUES($1,$2,$3,$4,$5,$6) RETURNING id`
	if id != 0 {
		q = `UPDATE market_account SET game_category=$2,account_desc=$3,price_fen=$4,screenshots=$5,brights=$6,
 status=$7,updated_at=now() WHERE id=$8 AND seller_id=$1 AND deleted_at IS NULL AND reserved_order_id IS NULL AND status IN(0,1) RETURNING id`
		args = append(args, state, id)
	}
	err := s.DB.QueryRowContext(ctx, q, args...).Scan(&id)
	return id, err
}

func (s *Store) Remove(ctx context.Context, id, user int64) error {
	return s.DB.QueryRowContext(ctx, `UPDATE market_account SET deleted_at=now()
 WHERE id=$1 AND seller_id=$2 AND deleted_at IS NULL AND reserved_order_id IS NULL AND status IN(0,1) RETURNING id`, id, user).Scan(&id)
}

// 从唯一收藏关系直接统计，不维护容易漂移的冗余计数。
const fields = `a.id,a.seller_id,a.game_category,a.account_desc,a.price_fen,a.screenshots,a.brights,
 floor(extract(epoch from a.updated_at))::bigint,CASE WHEN a.reserved_order_id IS NOT NULL THEN 4 ELSE a.status END,
 (SELECT count(*) FROM market_saved m WHERE m.account_id=a.id)`

func scan(row interface{ Scan(...any) error }) (*account.AccountInfo, error) {
	a := new(account.AccountInfo)
	var images, brights []byte
	err := row.Scan(&a.Id, &a.SellerId, &a.GameCategory, &a.AccountDesc, &a.PriceFen, &images, &brights, &a.UpdatedAtUnix, &a.Status, &a.CollectNum)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(images, &a.Screenshots); err != nil {
		return nil, err
	}
	return a, json.Unmarshal(brights, &a.Brights)
}

func (s *Store) Get(ctx context.Context, id int64) (*account.AccountInfo, error) {
	return scan(s.DB.QueryRowContext(ctx, "SELECT "+fields+" FROM market_account a WHERE a.id=$1 AND a.status=1 AND a.deleted_at IS NULL", id))
}

func (s *Store) List(ctx context.Context, q *account.ListAccountsRequest) (*account.ListAccountsResponse, error) {
	const from = ` FROM market_account a WHERE a.deleted_at IS NULL
 AND (($1::bigint=0 AND a.status=1) OR a.seller_id=$1)
 AND ($2::bigint=0 OR EXISTS(SELECT 1 FROM market_saved m WHERE m.user_id=$2 AND m.account_id=a.id))
 AND ($3::text='' OR a.game_category=$3)
 AND strpos(lower(a.account_desc),lower($4::text))>0
 AND a.price_fen >= $5 AND ($6::bigint IS NULL OR a.price_fen <= $6)`
	args := []any{q.OwnerId, q.SavedBy, q.GameCategory, q.Keyword, q.MinFen, q.MaxFen}
	// 同一快照中统计和取页，页码越界仍保留总数。
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	out := new(account.ListAccountsResponse)
	if err = tx.QueryRowContext(ctx, "SELECT count(*)"+from, args...).Scan(&out.Total); err != nil {
		return nil, err
	}
	column := "a.updated_at"
	if q.SortBy == "price" {
		column = "a.price_fen"
	} else if q.SortBy == "create_time" {
		column = "a.id"
	}
	direction := " DESC"
	if q.Ascending {
		direction = " ASC"
	}
	order := " ORDER BY " + column + direction + ",a.id" + direction
	rows, err := tx.QueryContext(ctx, "SELECT "+fields+from+order+" LIMIT $7 OFFSET $8", append(args, q.PageSize, int64(q.PageNo-1)*int64(q.PageSize))...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		a, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out.List = append(out.List, a)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

func (s *Store) Save(ctx context.Context, id, user int64, saved bool) error {
	if !saved {
		_, err := s.DB.ExecContext(ctx, "DELETE FROM market_saved WHERE account_id=$1 AND user_id=$2", id, user)
		return err
	}
	var found bool
	err := s.DB.QueryRowContext(ctx, `WITH visible AS (SELECT id FROM market_account WHERE id=$1 AND status=1 AND deleted_at IS NULL FOR SHARE),
 ins AS (INSERT INTO market_saved(user_id,account_id) SELECT $2,id FROM visible ON CONFLICT DO NOTHING)
 SELECT EXISTS(SELECT 1 FROM visible)`, id, user).Scan(&found)
	if err == nil && !found {
		return sql.ErrNoRows
	}
	return err
}

func (s *Store) Saved(ctx context.Context, user int64, ids []int64) ([]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.account_id FROM market_saved m JOIN market_account a ON a.id=m.account_id
 WHERE user_id=$1 AND m.account_id=ANY($2::bigint[]) AND a.status=1 AND a.deleted_at IS NULL ORDER BY m.account_id`, user, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}
