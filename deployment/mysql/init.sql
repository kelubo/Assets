-- =============================================================
-- 固定资产管理系统（Assets）数据库初始化脚本
-- 目标库：MySQL 8.0+（规划部署于 192.168.4.100:3306）
-- 建立日期：2026-12-10
--
-- 设计要点：
--   1. 新系统从零配置：公司/分类/密级码值由首次部署者自行录入（下方示例均注释）
--   2. 编号永久不变、不物理删除、报废只改状态
--   3. 编号 = 公司码 + 分类码 + 序号 + 密级档位码（末两位）
--   4. 03 档另设 secret_level（绝密/机密/秘密），建档锁定，不进编号
--   5. 码值是抽象码不是名称，改名不影响编号；码值建档后锁定不可改
--   6. IP/MAC/VLAN 等运行时网络配置属 CMDB 配置事实，资产台账不存副本
--      （台账只记物的固有属性与权属：编号、分类、密级、序列号、位置、部门、状态）
-- =============================================================

CREATE DATABASE IF NOT EXISTS `assets`
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_0900_ai_ci;

USE `assets`;

-- 1. 公司码值表（编号第 1 段）
CREATE TABLE `asset_company` (
  `id`           BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
  `company_code` VARCHAR(8)   NOT NULL COMMENT '公司码，编号第1段（如 01-/02-/03-），建档后锁定不可改',
  `company_name` VARCHAR(100) NOT NULL COMMENT '公司名称（权威源在 LDAP/HR，此处为同步副本）',
  `code_locked`  TINYINT      NOT NULL DEFAULT 0 COMMENT '码值锁定标记：0未锁定可改 1已建档锁定不可改',
  `created_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_company_code` (`company_code`),
  UNIQUE KEY `uk_company_name` (`company_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='公司码值表';

-- 2. 资产分类码值表（编号第 2 段）
CREATE TABLE `asset_category` (
  `id`            BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
  `category_code` VARCHAR(8)   NOT NULL COMMENT '分类码，编号第2段（如 01 显示器 / 02 主机），建档后锁定不可改',
  `category_name` VARCHAR(100) NOT NULL COMMENT '分类名称',
  `parent_id`     BIGINT       DEFAULT NULL COMMENT '父分类ID，预留层级分类',
  `code_locked`   TINYINT      NOT NULL DEFAULT 0 COMMENT '码值锁定标记',
  `created_at`    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_category_code` (`category_code`),
  UNIQUE KEY `uk_category_name` (`category_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='资产分类码值表';

-- 3. 密级档位码值表（编号第 4 段）
--    注意：这四档是"使用环境/网络域分类"，不是法定密级（法定密级只有绝密/机密/秘密三级）
CREATE TABLE `asset_grade` (
  `id`                BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
  `grade_code`        VARCHAR(2)  NOT NULL COMMENT '密级档位码，编号末两位：00非涉密/01中间转换/02内部工作/03涉密专用',
  `grade_name`        VARCHAR(50) NOT NULL COMMENT '档位名称',
  `need_secret_level` TINYINT     NOT NULL DEFAULT 0 COMMENT '是否需填 secret_level：03档=1，其余=0',
  `code_locked`       TINYINT     NOT NULL DEFAULT 0 COMMENT '码值锁定标记；档位语义一旦建档不可改',
  `created_at`        DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`        DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_grade_code` (`grade_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='密级档位码值表（使用环境分类，非法定密级）';

-- 4. 编号序号计数器（供 AssetCodeGenerator 使用，堵并发撞号）
--    用法：事务内 SELECT next_seq ... FOR UPDATE 取本次序号，再 UPDATE next_seq = next_seq + 1，提交。
--    报废不回收序号：记录不删，计数器只增不减。
CREATE TABLE `asset_code_seq` (
  `company_code`  VARCHAR(8) NOT NULL COMMENT '公司码',
  `category_code` VARCHAR(8) NOT NULL COMMENT '分类码',
  `next_seq`      INT        NOT NULL DEFAULT 1 COMMENT '下一个序号（1-9补零成01-09，10起不补）',
  PRIMARY KEY (`company_code`, `category_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='编号序号计数器';

-- 5. 资产主表
CREATE TABLE `asset` (
  `id`                 BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
  `asset_code`         VARCHAR(64)  NOT NULL COMMENT '固定资产编号=公司码+分类码+序号+密级档位码，建档后永久不变',
  `company_code`       VARCHAR(8)   NOT NULL COMMENT '公司码（编号第1段）',
  `category_code`      VARCHAR(8)   NOT NULL COMMENT '分类码（编号第2段）',
  `seq_no`             INT          NOT NULL COMMENT '序号（编号第3段，存下来便于追溯）',
  `grade_code`         VARCHAR(2)   NOT NULL COMMENT '密级档位码（编号第4段/末两位），建档后锁定不可改',
  `secret_level`       VARCHAR(10)  DEFAULT NULL COMMENT '法定密级：绝密/机密/秘密；仅03档有值，建档锁定，不进编号',
  `asset_name`         VARCHAR(200) NOT NULL COMMENT '资产名称',
  `model`              VARCHAR(100) DEFAULT NULL COMMENT '型号',
  `vendor`             VARCHAR(100) DEFAULT NULL COMMENT '厂商',
  `responsible_person` VARCHAR(100) DEFAULT NULL COMMENT '责任人（保密标识三要素：密级+编号+责任人）',
  `department`         VARCHAR(100) DEFAULT NULL COMMENT '所属部门',
  `usage_status`       VARCHAR(20)  NOT NULL DEFAULT '在用' COMMENT '使用状态：在用/闲置/报废等；报废只改状态不删除',
  `scrap_reason`       VARCHAR(500) DEFAULT NULL COMMENT '报废原因',
  `scrap_date`         DATE         DEFAULT NULL COMMENT '报废日期',
  `serial_number`      VARCHAR(255) DEFAULT NULL COMMENT '设备出厂序列号（固有标识，实物盘点核对用）',
  `location`           VARCHAR(200) DEFAULT NULL COMMENT '物理放置地点（物的台账属性）',
  `remark`             VARCHAR(500) DEFAULT NULL COMMENT '备注；01中转机可记交换设施合规/审查情况',
  `created_at`         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_asset_code` (`asset_code`),
  KEY `idx_company_category` (`company_code`, `category_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='资产主表（编号永不删除）';

-- 6. 硬件维保（保外）到期台账（从 CMDB 迁来，2026-12-22）
--    列名沿用 CMDB 的 create_time/update_time，便于从 cmdb 库原样迁移。
--    资产编号 asset_code 关联 asset.asset_code（跨表不建外键，靠编号关联）。
CREATE TABLE `warranty_info` (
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

-- =============================================================
-- 种子数据：从零配置，以下仅为示例，按实际自行 INSERT
-- =============================================================

-- 公司码（第 1 段）：按真实公司填，名称从 LDAP/HR 同步
-- INSERT INTO `asset_company` (`company_code`, `company_name`) VALUES
--   ('01-', '示例公司A'),
--   ('02-', '示例公司B');

-- 资产分类码（第 2 段）：按实际分类填
-- INSERT INTO `asset_category` (`category_code`, `category_name`) VALUES
--   ('01', '显示器'),
--   ('02', '主机'),
--   ('03', '笔记本');

-- 密级档位码（第 4 段）：四档已定案，随脚本初始化（2026-12-10）
-- 这套是使用环境/网络域分类，非法定密级；法定密级存 asset.secret_level（仅03档）
-- 档位语义建档后不可改：改档位名会让历史编号(末两位03)的解释变味
INSERT INTO `asset_grade` (`grade_code`, `grade_name`, `need_secret_level`) VALUES
  ('00', '非涉密', 0),
  ('01', '中间转换', 0),
  ('02', '内部工作', 0),
  ('03', '涉密专用', 1);

-- 7. 物理放置地点码值表（方案A：受控码值，取代自由文本）
--    地点是可变台账属性，不进编号；code_locked 防已引用地点改名失配。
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

-- 8. 厂商/型号四级码值树（单表 parent_id 树形）
--    厂商→产品线→系列→型号；型号可直接挂产品线（最多四级）。
--    业务表 asset 只存厂商名+型号名，产品线/系列仅做筛选助手。
CREATE TABLE IF NOT EXISTS `asset_vendor_model` (
  `id`          BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
  `node_type`   VARCHAR(20)  NOT NULL COMMENT '节点类型：vendor/product_line/series/model',
  `node_name`   VARCHAR(100) NOT NULL COMMENT '节点名称',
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

-- 9. 资产变更审计（台账字段变更记录，谁/何时/改了什么）
--    编号/公司码/分类码/密级码建档锁定不进审计；报废走 scrap 接口单独记。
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

-- =============================================================
-- 可选：数据库层强制"编号永不删除"（落实业务铁律）
-- 执行后任何 DELETE FROM asset 都会被拒绝；测试期可暂不执行本段。
-- =============================================================
-- DELIMITER //
-- CREATE TRIGGER `trg_asset_no_delete`
-- BEFORE DELETE ON `asset`
-- FOR EACH ROW
-- BEGIN
--   SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '禁止删除资产记录，报废请改 usage_status';
-- END//
-- DELIMITER ;
