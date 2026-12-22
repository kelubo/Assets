-- Assets 码值表增强：增量迁移脚本（第②批）
-- 执行：mysql -h 192.168.4.100 -uroot -p assets < dict_migration.sql
-- 幂等：IF NOT EXISTS，不改动已有码值表结构。

-- 1. 物理放置地点码值表（方案A：受控码值，取代自由文本）
--    地点是可变台账属性（设备会搬动），故不进编号、不锁定语义；code_locked 只防误删。
--    CMDB 原 8 个值：房间907/908/909/911/912、机房、仓库、保密室900。
CREATE TABLE IF NOT EXISTS `asset_location` (
  `id`            BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
  `location_code` VARCHAR(20)  NOT NULL COMMENT '地点码（短码，如 R907 / JIFANG / CK）',
  `location_name` VARCHAR(100) NOT NULL COMMENT '地点显示名（如 房间907 / 机房 / 仓库）',
  `sort_order`    INT          NOT NULL DEFAULT 0 COMMENT '排序序号',
  `code_locked`   TINYINT      NOT NULL DEFAULT 0 COMMENT '锁定标记：已引用的地点改名会失配，锁定后不可改',
  `created_at`    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_location_code` (`location_code`),
  UNIQUE KEY `uk_location_name` (`location_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='物理放置地点码值表';

-- 2. 厂商/型号四级码值树（单表 parent_id 树形）
--    层级：厂商(vendor) → 产品线(product_line) → 系列(series) → 型号(model)
--    "最多四级"：型号可直接挂产品线（金士顿→存储介质→型号），也可挂系列下（威刚→存储介质→SP580→型号）。
--    业务表 asset 只存厂商名+型号名两个字符串（沿用 CMDB 约定），产品线/系列仅做筛选助手、不进台账。
--    节点一旦被资产引用，改名会让历史字符串失配，故需锁定。
CREATE TABLE IF NOT EXISTS `asset_vendor_model` (
  `id`          BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
  `node_type`   VARCHAR(20)  NOT NULL COMMENT '节点类型：vendor/product_line/series/model',
  `node_name`   VARCHAR(100) NOT NULL COMMENT '节点名称（厂商名/产品线名/系列名/型号名）',
  `parent_id`   BIGINT       NOT NULL DEFAULT 0 COMMENT '父节点ID，一级厂商为 0',
  `sort_order`  INT          NOT NULL DEFAULT 0 COMMENT '同级排序序号',
  `code_locked` TINYINT      NOT NULL DEFAULT 0 COMMENT '锁定标记：被资产引用的节点不可改名/删除',
  `created_at`  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_parent_name` (`parent_id`, `node_name`),
  KEY `idx_node_type` (`node_type`),
  KEY `idx_parent` (`parent_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='厂商型号四级码值树（parent_id 树形）';
