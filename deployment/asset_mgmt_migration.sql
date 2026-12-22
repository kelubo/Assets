-- Assets 资产管理能力增强：增量迁移脚本（第①批）
-- 执行：mysql -h 192.168.4.100 -uroot -p assets < asset_mgmt_migration.sql
-- 幂等：IF NOT EXISTS，不改动已有 6 张表的数据。

-- 资产变更审计：记录台账字段的每次变更（谁、何时、改了什么）。
-- 编号/公司码/分类码/密级码建档锁定，不进审计；报废走 scrap 接口单独记。
CREATE TABLE IF NOT EXISTS `asset_change_log` (
  `id`          BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
  `asset_code`  VARCHAR(64)  NOT NULL COMMENT '固定资产编号（关联 asset.asset_code）',
  `field_name`  VARCHAR(50)  NOT NULL COMMENT '变更字段名（JSON 键名）',
  `old_value`   VARCHAR(500) DEFAULT NULL COMMENT '变更前值',
  `new_value`   VARCHAR(500) DEFAULT NULL COMMENT '变更后值',
  `operator`    VARCHAR(100) DEFAULT NULL COMMENT '操作人（登录用户名；未启用认证时为 system）',
  `change_time` DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '变更时间',
  PRIMARY KEY (`id`),
  KEY `idx_acl_asset_code` (`asset_code`),
  KEY `idx_acl_time` (`change_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='资产台账变更审计';
