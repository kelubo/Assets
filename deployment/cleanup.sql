-- =============================================================
-- Assets 连调测试数据清理脚本
-- 用途：删除 smoketest.py 写入的测试资产与测试码值
-- 注意：资产业务铁律是"永不删除"，但连调测试数据不是真实资产，
--       且测试码值为专用 99- / 99，可安全按码值前缀精准清除。
-- 执行前请确认测试码值前缀未被真实数据占用。
-- =============================================================

USE `assets`;

-- 1. 先看将删除什么（执行删除前务必核对）
SELECT id, asset_code, asset_name, company_code, usage_status
FROM `asset`
WHERE company_code = '99-' OR asset_name LIKE '【连调测试】%';

-- 2. 删除测试资产（仅限测试码值/测试前缀）
DELETE FROM `asset`
WHERE company_code = '99-' OR asset_name LIKE '【连调测试】%';

-- 3. 重置测试分类的序号计数器（否则下次测试从上次序号续）
DELETE FROM `asset_code_seq`
WHERE company_code = '99-' AND category_code = '99';

-- 4. 删除测试码值
DELETE FROM `asset_category` WHERE category_code = '99';
DELETE FROM `asset_company`  WHERE company_code = '99-';

-- 5. 验证清理干净（应全为 0）
SELECT
  (SELECT COUNT(*) FROM `asset` WHERE company_code = '99-')           AS asset_left,
  (SELECT COUNT(*) FROM `asset_category` WHERE category_code = '99')  AS category_left,
  (SELECT COUNT(*) FROM `asset_company` WHERE company_code = '99-')   AS company_left;
