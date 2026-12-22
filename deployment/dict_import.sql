-- Assets 码值历史数据导入（第③批）
-- 来源：CMDB sys_master 50000（厂商型号四级树 14 节点）+ 30000（放置地点 8 值）
-- 执行：mysql -h 192.168.4.100 -uroot -p assets < dict_import.sql
-- 幂等：全部 INSERT IGNORE + SELECT 取 id，重复执行不产生重复记录。
--
-- ⚠️ 执行前先跑文末「验证查询」，确认 asset 表里的 vendor/model/location 真实值与下面码值一致。
--    若历史值是「戴尔」「保密室900」这类非标准写法，需先补对应节点或做映射，否则编辑时级联匹配不上。

-- ============ 一、放置地点（8 个） ============
INSERT IGNORE INTO asset_location (location_code, location_name, sort_order) VALUES
  ('R907',  '房间907',       10),
  ('R908',  '房间908',       20),
  ('R909',  '房间909',       30),
  ('R911',  '房间911',       40),
  ('R912',  '房间912',       50),
  ('JIFANG','机房',          60),
  ('CANGKU','仓库',          70),
  ('BAOMI', '保密室（900）', 80);

-- ============ 二、厂商型号四级树 ============
-- 一级：厂商（parent_id=0）
INSERT IGNORE INTO asset_vendor_model (node_type, node_name, parent_id, sort_order) VALUES
  ('vendor', '戴尔（Dell）',      0, 10),
  ('vendor', 'HKC',              0, 20),
  ('vendor', '惠普（HP）',        0, 30),
  ('vendor', '威刚（ADATA）',     0, 40),
  ('vendor', '金士顿（Kingston）',0, 50),
  ('vendor', 'MakeID',           0, 60),
  ('vendor', 'H3C',              0, 70);

-- 取厂商 id（幂等：INSERT IGNORE 后用 SELECT 取，不依赖 LAST_INSERT_ID）
SET @v_dell     = (SELECT id FROM asset_vendor_model WHERE node_type='vendor' AND node_name='戴尔（Dell）' AND parent_id=0);
SET @v_hkc      = (SELECT id FROM asset_vendor_model WHERE node_type='vendor' AND node_name='HKC' AND parent_id=0);
SET @v_hp       = (SELECT id FROM asset_vendor_model WHERE node_type='vendor' AND node_name='惠普（HP）' AND parent_id=0);
SET @v_adata    = (SELECT id FROM asset_vendor_model WHERE node_type='vendor' AND node_name='威刚（ADATA）' AND parent_id=0);
SET @v_kingston = (SELECT id FROM asset_vendor_model WHERE node_type='vendor' AND node_name='金士顿（Kingston）' AND parent_id=0);

-- 二级：产品线
INSERT IGNORE INTO asset_vendor_model (node_type, node_name, parent_id, sort_order) VALUES
  ('product_line', '服务器',   @v_dell,     10),
  ('product_line', '存储介质', @v_adata,    10),
  ('product_line', '存储介质', @v_kingston, 10),
  ('product_line', '内存',     @v_kingston, 20);

-- 取两条同名「存储介质」的 id（按 parent 区分）
SET @pl_adata = (SELECT id FROM asset_vendor_model WHERE node_type='product_line' AND node_name='存储介质' AND parent_id=@v_adata);
SET @pl_king  = (SELECT id FROM asset_vendor_model WHERE node_type='product_line' AND node_name='存储介质' AND parent_id=@v_kingston);

-- 三级：系列（威刚 SP580）
INSERT IGNORE INTO asset_vendor_model (node_type, node_name, parent_id, sort_order)
  SELECT 'series', 'SP580', @pl_adata, 10 WHERE @pl_adata IS NOT NULL;
SET @s_sp580 = (SELECT id FROM asset_vendor_model WHERE node_type='series' AND node_name='SP580' AND parent_id=@pl_adata);

-- 四级：型号（威刚 SP580 → ASP580SS-240GM；金士顿存储介质 → SA400S37/960GCN）
INSERT IGNORE INTO asset_vendor_model (node_type, node_name, parent_id, sort_order)
  SELECT 'model', 'ASP580SS-240GM', @s_sp580, 10 WHERE @s_sp580 IS NOT NULL;
INSERT IGNORE INTO asset_vendor_model (node_type, node_name, parent_id, sort_order)
  SELECT 'model', 'SA400S37/960GCN', @pl_king, 10 WHERE @pl_king IS NOT NULL;

-- ============ 三、验证查询（执行前后都跑） ============
-- 1. 导入结果：应为 7厂商 + 4产品线 + 1系列 + 2型号 = 14 节点
-- SELECT node_type, COUNT(*) n FROM asset_vendor_model GROUP BY node_type;
-- 2. 地点应为 8 条
-- SELECT COUNT(*) FROM asset_location;
-- 3. 关键：asset 表历史 vendor/model/location 的真实取值（看能否对上码值）
-- SELECT vendor, COUNT(*) n FROM asset GROUP BY vendor ORDER BY n DESC;
-- SELECT model, COUNT(*) n FROM asset GROUP BY model ORDER BY n DESC;
-- SELECT location, COUNT(*) n FROM asset GROUP BY location ORDER BY n DESC;
-- 4. 失配检查（非空且不在码值表里的值）——有结果说明需要补节点/映射
-- SELECT DISTINCT a.vendor FROM asset a WHERE a.vendor IS NOT NULL AND a.vendor<>''
--   AND a.vendor NOT IN (SELECT node_name FROM asset_vendor_model WHERE node_type='vendor');
-- SELECT DISTINCT a.location FROM asset a WHERE a.location IS NOT NULL AND a.location<>''
--   AND a.location NOT IN (SELECT location_name FROM asset_location);
