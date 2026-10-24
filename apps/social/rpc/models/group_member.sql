CREATE TABLE IF NOT EXISTS `group_member` (
 `id` BIGINT NOT NULL AUTO_INCREMENT,
 `group_id` BIGINT NOT NULL COMMENT '群ID',
 `user_id` BIGINT NOT NULL COMMENT '成员用户ID',
 `role` TINYINT NOT NULL DEFAULT 0 COMMENT '0普通成员，1群主',
 `created_at` TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '本次入群时间',
 PRIMARY KEY (`id`),
 UNIQUE KEY `uk_group_user` (`group_id`, `user_id`),
 KEY `idx_user_group` (`user_id`, `group_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='当前群成员';
