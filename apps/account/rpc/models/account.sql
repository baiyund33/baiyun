BEGIN;
CREATE TABLE IF NOT EXISTS market_account (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 seller_id bigint NOT NULL CHECK(seller_id>0),
 game_category varchar(64) NOT NULL,
 account_desc varchar(2000) NOT NULL,
 price_fen bigint NOT NULL CHECK(price_fen BETWEEN 1 AND 99999999999),
 screenshots jsonb NOT NULL CHECK(jsonb_array_length(screenshots)<=9),
 brights jsonb NOT NULL CHECK(jsonb_array_length(brights) BETWEEN 1 AND 6),
 status smallint NOT NULL DEFAULT 1 CHECK(status BETWEEN 0 AND 3),
 updated_at timestamptz NOT NULL DEFAULT now(),
 deleted_at timestamptz
);
ALTER TABLE market_account ADD COLUMN IF NOT EXISTS reserved_order_id bigint;
CREATE INDEX IF NOT EXISTS market_public ON market_account(updated_at DESC,id DESC) WHERE status=1 AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS market_owner ON market_account(seller_id,updated_at DESC,id DESC) WHERE deleted_at IS NULL;
CREATE TABLE IF NOT EXISTS market_saved (
 user_id bigint NOT NULL CHECK(user_id>0),
 account_id bigint NOT NULL REFERENCES market_account(id),
 PRIMARY KEY(user_id,account_id)
);
CREATE INDEX IF NOT EXISTS market_saved_account ON market_saved(account_id);
COMMIT;
