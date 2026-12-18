BEGIN;
CREATE TABLE IF NOT EXISTS promotion_coupon (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 name varchar(80) NOT NULL CHECK (length(btrim(name))>0),
 discount_type smallint NOT NULL CHECK(discount_type BETWEEN 1 AND 4),
 threshold_amount bigint NOT NULL CHECK(threshold_amount BETWEEN 0 AND 99999999999),
 discount_value bigint NOT NULL CHECK(discount_value BETWEEN 1 AND 99999999999),
 max_discount_amount bigint NOT NULL CHECK(max_discount_amount BETWEEN 0 AND 99999999999),
 total_num integer NOT NULL CHECK(total_num BETWEEN 1 AND 1000000),
 user_limit integer NOT NULL CHECK(user_limit BETWEEN 1 AND total_num),
 obtain_way smallint NOT NULL CHECK(obtain_way IN(1,2)),
 scopes jsonb NOT NULL CHECK(jsonb_array_length(scopes)<=50),
 issue_num integer NOT NULL DEFAULT 0 CHECK(issue_num BETWEEN 0 AND total_num),
 issue_begin bigint NOT NULL DEFAULT 0,
 issue_end bigint NOT NULL DEFAULT 0,
 term_days integer NOT NULL DEFAULT 0,
 term_begin bigint NOT NULL DEFAULT 0,
 term_end bigint NOT NULL DEFAULT 0,
 paused boolean NOT NULL DEFAULT false,
 creator_id bigint NOT NULL CHECK(creator_id>0),
 CHECK(discount_type NOT IN(1,4) OR threshold_amount>0),
 CHECK(discount_type<>2 OR discount_value<100),
 CHECK((issue_end=0 AND issue_num=0) OR
   (issue_end>issue_begin AND ((term_days BETWEEN 1 AND 3650 AND term_begin=0 AND term_end=0)
   OR (term_days=0 AND term_end>term_begin AND term_end>=issue_end))))
);
CREATE TABLE IF NOT EXISTS promotion_user_coupon (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 coupon_id bigint NOT NULL REFERENCES promotion_coupon(id),
 user_id bigint NOT NULL CHECK(user_id>0),
 claimed_at bigint NOT NULL,
 valid_from bigint NOT NULL,
 valid_until bigint NOT NULL CHECK(valid_until>valid_from),
 code_serial integer CHECK(code_serial>0),
 used_at bigint,
 UNIQUE(coupon_id,code_serial)
);
ALTER TABLE promotion_user_coupon ADD COLUMN IF NOT EXISTS locked_order_id bigint;
CREATE INDEX IF NOT EXISTS promo_user_wallet ON promotion_user_coupon(user_id,id DESC);
CREATE INDEX IF NOT EXISTS promo_claim_limit ON promotion_user_coupon(coupon_id,user_id);
CREATE INDEX IF NOT EXISTS promo_public ON promotion_coupon(id DESC) WHERE obtain_way=1 AND NOT paused;
COMMIT;
