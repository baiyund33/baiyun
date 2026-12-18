BEGIN;
CREATE TABLE IF NOT EXISTS trade_order (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 buyer_id bigint NOT NULL, seller_id bigint NOT NULL CHECK(seller_id<>buyer_id),
 account_id bigint NOT NULL REFERENCES market_account(id),
 request_id varchar(64) NOT NULL,
 title text NOT NULL, original_fen bigint NOT NULL CHECK(original_fen>0),
 payable_fen bigint NOT NULL CHECK(payable_fen BETWEEN 0 AND original_fen),
 coupon_ids bigint[] NOT NULL CHECK(cardinality(coupon_ids)<=2),
 status smallint NOT NULL DEFAULT 1 CHECK(status BETWEEN 1 AND 5),
 created_at bigint NOT NULL, expires_at bigint NOT NULL CHECK(expires_at>created_at),
 paid_at bigint NOT NULL DEFAULT 0, shipped_at bigint NOT NULL DEFAULT 0,
 finished_at bigint NOT NULL DEFAULT 0, closed_at bigint NOT NULL DEFAULT 0,
 reason text NOT NULL DEFAULT '',
 UNIQUE(buyer_id,request_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS trade_one_sale ON trade_order(account_id) WHERE status<>5;
CREATE INDEX IF NOT EXISTS trade_expiry ON trade_order(expires_at) WHERE status=1;
CREATE INDEX IF NOT EXISTS trade_buyer ON trade_order(buyer_id,id DESC);
CREATE INDEX IF NOT EXISTS trade_seller ON trade_order(seller_id,id DESC);
CREATE TABLE IF NOT EXISTS trade_notice (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 order_id bigint NOT NULL REFERENCES trade_order(id),
 status smallint NOT NULL, reason text NOT NULL, created_at bigint NOT NULL,
 UNIQUE(order_id,status)
);
COMMIT;
