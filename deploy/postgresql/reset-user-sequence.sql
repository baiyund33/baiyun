-- 仅在停写并完成保留ID的数据导入后执行。
SELECT setval(pg_get_serial_sequence('"user"', 'id'),
 COALESCE((SELECT MAX(id) FROM "user"), 1),
 EXISTS(SELECT 1 FROM "user"));
ANALYZE "user";
