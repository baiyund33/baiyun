-- 仅在停写并完成保留ID的数据导入后执行。
DO $$
DECLARE t text; last_id bigint;
BEGIN
 FOREACH t IN ARRAY ARRAY['friend','friend_request','chat_group','group_member'] LOOP
  EXECUTE format('SELECT MAX(id) FROM %I', t) INTO last_id;
  PERFORM setval(pg_get_serial_sequence(t, 'id'), COALESCE(last_id,1), last_id IS NOT NULL);
  EXECUTE format('ANALYZE %I', t);
 END LOOP;
END $$;
