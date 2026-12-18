BEGIN;
CREATE TABLE IF NOT EXISTS market_inquiry (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 account_id bigint NOT NULL REFERENCES market_account(id),
 buyer_id bigint NOT NULL CHECK (buyer_id>0),
 seller_id bigint NOT NULL CHECK (seller_id>0 AND seller_id<>buyer_id),
 buyer_blocked boolean NOT NULL DEFAULT false,
 seller_blocked boolean NOT NULL DEFAULT false,
 latest_id bigint NOT NULL DEFAULT 0,
 UNIQUE (account_id,buyer_id)
);
CREATE INDEX IF NOT EXISTS inquiry_buyer ON market_inquiry(buyer_id,latest_id DESC);
CREATE INDEX IF NOT EXISTS inquiry_seller ON market_inquiry(seller_id,latest_id DESC);
CREATE TABLE IF NOT EXISTS market_inquiry_message (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 thread_id bigint NOT NULL REFERENCES market_inquiry(id),
 sender_id bigint NOT NULL CHECK(sender_id>0),
 content varchar(1000) NOT NULL CHECK(length(btrim(content))>0),
 sent_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS inquiry_history ON market_inquiry_message(thread_id,id DESC);
CREATE INDEX IF NOT EXISTS inquiry_rate ON market_inquiry_message(sender_id,sent_at DESC);
COMMIT;
