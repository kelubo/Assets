-- =============================================================
-- Assets 维保模块增量迁移（生产环境用）
-- 适用：已有 assets 库，只需新增 warranty_info 表
-- 执行：mysql -u root -p assets < warranty_migration.sql
-- 幂等：IF NOT EXISTS，重复执行不报错
-- 日期：2026-12-22
-- =============================================================

CREATE TABLE IF NOT EXISTS `warranty_info` (
  `id`              INT          NOT NULL AUTO_INCREMENT COMMENT '主键',
  `name`            VARCHAR(200) NOT NULL COMMENT '设备名称',
  `device_type`     VARCHAR(50)  DEFAULT NULL COMMENT '设备类型（服务器/网络/存储/其他）',
  `vendor`          VARCHAR(200) DEFAULT NULL COMMENT '原厂/供应商',
  `asset_code`      VARCHAR(64)  DEFAULT NULL COMMENT '资产编号（关联 asset.asset_code）',
  `serial_no`       VARCHAR(255) DEFAULT NULL COMMENT '序列号/SN',
  `buy_date`        DATE         DEFAULT NULL COMMENT '购买日期',
  `warranty_start`  DATE         DEFAULT NULL COMMENT '保外起始日期',
  `warranty_end`    DATE         DEFAULT NULL COMMENT '维保到期（保外）日期，告警基准',
  `owner_email`     VARCHAR(255) DEFAULT NULL COMMENT '告警收件邮箱，逗号分隔',
  `remind_days`     INT          DEFAULT NULL COMMENT '提前告警天数（默认 30）',
  `last_alert_date` DATE         DEFAULT NULL COMMENT '最近告警日期（当日去重）',
  `remark`          VARCHAR(500) DEFAULT NULL COMMENT '备注',
  `create_time`     DATETIME     DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time`     DATETIME     DEFAULT NULL ON UPDATE CURRENT_TIMESTAMP COMMENT '修改时间',
  PRIMARY KEY (`id`) USING BTREE,
  KEY `idx_warranty_end` (`warranty_end`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='硬件维保到期台账';
