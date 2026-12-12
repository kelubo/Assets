#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
CMDB → Assets 存量固定资产离线迁移脚本。

定位：一次性离线运维动作，跑完即结束；不是两个系统之间的运行时接口。
      运行时两系统各自独立、只走接口协作，绝不互连对方数据库。

数据源（同一台 MySQL 192.168.4.100:3306 上的两个库）：
  - cmdb.sys_master  ：公司 / 固定资产分类 / 涉密等级 三类码值
  - cmdb.devices     ：固定资产台账
目标：
  - assets.asset_company / asset_category / asset_grade
  - assets.asset
  - assets.asset_code_seq（编号计数器）

关键规则：
  1. 编号继承：CMDB 的 device_id 原样作为 asset_code，不重新生成。
  2. 序号解析：device_id = 公司码 + 分类码 + 序号 + 密级码，中间段即序号。
  3. 计数器  ：按 (公司码, 分类码) 取 max(序号)+1，保证后续新建不撞号。
  4. 码值锁定：迁过来的公司 / 分类 / 密级码值 code_locked=1（已有资产引用）。
  5. 字段裁剪：IP / MAC / OS / 槽位 / 内存编号 / 路由器 / 保修期 / 激活时间 /
               硬盘序列号等运行时配置字段不迁——它们仍归 CMDB 管。
  6. 报废原样：usage_status='报废' 连同 scrap_reason / scrap_date 继承，不删记录。
  7. 涉密档位：CMDB 只有 00/01/02 三档、现网无 03 涉密资产；若遇到 03 档则
               跳过并告警（Assets 03 档需填 secret_level，无法从 CMDB 推断）。

幂等：所有写入用 INSERT IGNORE / GREATEST，重复执行不会产生重复数据或倒退计数器。

依赖：pip3 install pymysql

用法：
  # 0. 本地自检（不连库，验证映射/编号解析/计数器逻辑）
  python3 migrate_from_cmdb.py --self-test

  # 1. 预览（连库只读，打印统计与样例，不写任何数据）—— 默认模式
  python3 migrate_from_cmdb.py \
      --cmdb-dsn 'root:PASSWORD@tcp(192.168.4.100:3306)/cmdb' \
      --assets-dsn 'root:PASSWORD@tcp(192.168.4.100:3306)/assets' --dry-run

  # 2. 确认无误后实际执行
  python3 migrate_from_cmdb.py \
      --cmdb-dsn 'root:PASSWORD@tcp(192.168.4.100:3306)/cmdb' \
      --assets-dsn 'root:PASSWORD@tcp(192.168.4.100:3306)/assets' --apply
"""

import argparse
import os
import re
import sys
from collections import Counter

try:
    import pymysql
    import pymysql.cursors
except ImportError:
    pymysql = None


DSN_RE = re.compile(
    r"^(?P<user>[^:]+):(?P<pw>[^@]*)@tcp\((?P<host>[^:]+):(?P<port>\d+)\)/(?P<db>.+)$"
)


def parse_dsn(dsn):
    """解析 user:pw@tcp(host:port)/db 为 pymysql 连接参数。"""
    m = DSN_RE.match(dsn or "")
    if not m:
        raise ValueError(f"DSN 格式错误：{dsn!r}，应为 user:pw@tcp(host:port)/db")
    return {
        "user": m.group("user"),
        "password": m.group("pw"),
        "host": m.group("host"),
        "port": int(m.group("port")),
        "database": m.group("db"),
        "charset": "utf8mb4",
        "cursorclass": pymysql.cursors.DictCursor,
    }


def connect(dsn):
    if pymysql is None:
        raise RuntimeError("缺少 pymysql，请先执行：pip3 install pymysql")
    return pymysql.connect(**parse_dsn(dsn))


# ---------------------------------------------------------------------------
# 纯函数：映射逻辑（self-test 与实跑共用，保证自检覆盖真实逻辑）
# ---------------------------------------------------------------------------

REMARK_COMPANY = "公司"
REMARK_CATEGORY = "固定资产"
REMARK_GRADE = "涉密等级"


def build_master_maps(rows):
    """
    从 sys_master 行构造 three maps: name -> fixed_assets_code。
    rows: list of dict(id, code, name, remark, fixed_assets_code, parent_id)
    返回 (company_map, category_map, grade_map)
    """
    company, category, grade = {}, {}, {}
    for r in rows:
        name = (r.get("name") or "").strip()
        code = (r.get("fixed_assets_code") or "").strip()
        remark = (r.get("remark") or "").strip()
        if not name or not code:
            continue
        if remark == REMARK_COMPANY:
            company[name] = code
        elif remark == REMARK_CATEGORY:
            category[name] = code
        elif remark == REMARK_GRADE:
            grade[name] = code
    return company, category, grade


def parse_device_code(device_id, company_code, category_code, grade_code):
    """
    从 CMDB 编号解析序号：编号 = 公司码 + 分类码 + 序号 + 密级码。
    返回序号 int，格式不符返回 None。
    """
    if not device_id:
        return None
    prefix = company_code + category_code
    if not device_id.startswith(prefix) or not device_id.endswith(grade_code):
        return None
    mid = device_id[len(prefix): len(device_id) - len(grade_code)]
    if not mid.isdigit():
        return None
    return int(mid)


SKIP_REASON = {
    "no_code": "编号为空",
    "bad_company": "公司在码值表中找不到",
    "bad_category": "分类在码值表中找不到",
    "bad_grade": "密级在码值表中找不到",
    "secret03": "03 涉密档需 secret_level，CMDB 无法提供",
    "bad_code_format": "编号格式无法解析序号",
}


def resolve_from_code(device_id, company_codes, category_codes, grade_codes):
    """
    从编号反推 公司码/分类码/序号/密级码 —— 编号是资产域权威，永久不变。
    CMDB 的中文名字段存在脏数据（公司名带后缀、分类字典缺项等），
    因此一律以编号结构为准：编号 = 公司码 + 分类码 + 序号 + 密级码。
    返回 (company_code, category_code, seq_no, grade_code) 或 None。
    """
    if not device_id:
        return None
    # 公司码：按长度降序匹配前缀（如 01- / 02- / 03-）
    company_code = None
    for cand in sorted(company_codes, key=len, reverse=True):
        if device_id.startswith(cand):
            company_code = cand
            break
    if not company_code:
        return None
    # 密级码：从末尾取（取最长匹配）
    grade_code = None
    for cand in grade_codes:
        if device_id.endswith(cand) and (grade_code is None or len(cand) > len(grade_code)):
            grade_code = cand
    if not grade_code:
        return None
    mid = device_id[len(company_code): len(device_id) - len(grade_code)]
    # 分类码固定 2 位，其后为序号
    if len(mid) < 3:
        return None
    category_code, seq = mid[:2], mid[2:]
    if category_code not in category_codes or not seq.isdigit():
        return None
    return company_code, category_code, int(seq), grade_code


def map_device(dev, company_map, category_map, grade_map, warnings=None):
    """
    把一条 cmdb.devices 映射为 assets.asset 的 dict。
    编号扫描权威来源；中文名仅交叉校验，不一致记入 warnings 但不阻断迁移。
    返回 (row, None) 或 (None, skip_reason)。
    """
    device_id = (dev.get("device_id") or "").strip()
    if not device_id:
        return None, "no_code"

    parsed = resolve_from_code(
        device_id,
        set(company_map.values()),
        set(category_map.values()),
        set(grade_map.values()),
    )
    if parsed is None:
        return None, "bad_code_format"
    company_code, category_code, seq_no, grade_code = parsed
    if grade_code == "03":
        return None, "secret03"

    # 交叉校验：CMDB 中文字段与编号码值不一致时告警（不阻断，编号为准）
    if warnings is not None:
        dev_company = (dev.get("company") or "").strip()
        dev_type = (dev.get("type") or "").strip()
        name_company = company_map.get(dev_company)
        name_category = category_map.get(dev_type)
        if dev_company and name_company != company_code:
            warnings.append((device_id,
                f"公司名『{dev_company}』反查={name_company or '无'}，编号公司码={company_code}，以编号为准"))
        if dev_type and name_category != category_code:
            warnings.append((device_id,
                f"分类名『{dev_type}』反查={name_category or '无'}，编号分类码={category_code}，以编号为准"))

    row = {
        "asset_code": device_id,
        "company_code": company_code,
        "category_code": category_code,
        "seq_no": seq_no,
        "grade_code": grade_code,
        "secret_level": None,
        "asset_name": (dev.get("device_name") or "").strip() or device_id,
        "model": (dev.get("model") or "").strip() or None,
        "vendor": (dev.get("vendor") or "").strip() or None,
        "responsible_person": (dev.get("responsible_person") or "").strip() or None,
        "department": (dev.get("department") or "").strip() or None,
        "usage_status": (dev.get("usage_status") or "").strip() or "在用",
        "scrap_reason": (dev.get("scrap_reason") or "").strip() or None,
        "scrap_date": dev.get("scrap_date"),
        "serial_number": (dev.get("device_serial_number") or "").strip() or None,
        "location": (dev.get("location") or "").strip() or None,
        "remark": (dev.get("used") or "").strip() or None,
    }
    return row, None


GRADE_NEED_SECRET = {"03": 1}
GRADE_NAMES = {"00": "非涉密", "01": "中间转换", "02": "内部工作", "03": "涉密专用"}


def build_grade_rows(grade_map):
    """Assets 四档密级种子：CMDB 有三档则沿用其码值，03 档补齐。"""
    rows = []
    for code in ("00", "01", "02", "03"):
        name = GRADE_NAMES[code]
        # 名称优先用 CMDB 里的真实档位名（反查 code -> name）
        for n, c in grade_map.items():
            if c == code:
                name = n
                break
        rows.append((code, name, GRADE_NEED_SECRET.get(code, 0), 1))
    return rows


def build_company_rows(company_map):
    return [(code, name, 1) for name, code in company_map.items()]


def build_category_rows(category_map):
    return [(code, name, 1) for name, code in category_map.items()]


def build_counters(asset_rows):
    """按 (公司码, 分类码) 取 max(序号)+1。"""
    max_seq = {}
    for a in asset_rows:
        key = (a["company_code"], a["category_code"])
        max_seq[key] = max(max_seq.get(key, 0), a["seq_no"])
    return [(c, cat, s + 1) for (c, cat), s in sorted(max_seq.items())]


# ---------------------------------------------------------------------------
# 自检
# ---------------------------------------------------------------------------

SELF_TEST_MASTERS = [
    {"id": 1, "code": "1", "name": "示例公司A", "remark": "公司", "fixed_assets_code": "01-", "parent_id": None},
    {"id": 2, "code": "1", "name": "示例公司B", "remark": "公司", "fixed_assets_code": "02-", "parent_id": None},
    {"id": 3, "code": "10000", "name": "显示器", "remark": "固定资产", "fixed_assets_code": "01", "parent_id": None},
    {"id": 4, "code": "10000", "name": "主机", "remark": "固定资产", "fixed_assets_code": "02", "parent_id": None},
    {"id": 5, "code": "14000", "name": "非涉密", "remark": "涉密等级", "fixed_assets_code": "00", "parent_id": None},
    {"id": 6, "code": "14000", "name": "内部工作", "remark": "涉密等级", "fixed_assets_code": "02", "parent_id": None},
]

SELF_TEST_DEVICES = [
    {"device_id": "01-010100", "company": "示例公司A", "type": "显示器", "classification": "非涉密",
     "device_name": "三星显示器", "model": "S24", "vendor": "三星", "responsible_person": "张三",
     "department": "信息部", "usage_status": "在用", "device_serial_number": "SN001",
     "location": "3楼", "used": "办公", "ip_address": "192.168.1.10", "mac_address": "AA:BB"},
    {"device_id": "02-020202", "company": "示例公司B", "type": "主机", "classification": "内部工作",
     "device_name": "联想主机", "model": "M720", "vendor": "联想", "responsible_person": "李四",
     "department": "财务部", "usage_status": "报废", "scrap_reason": "到报废年限", "scrap_date": "2026-01-01",
     "device_serial_number": "SN002", "location": "库房", "used": "", "ip_address": "192.168.1.11"},
    {"device_id": "01-010999", "company": "不存在的公司", "type": "显示器", "classification": "非涉密",
     "device_name": "孤儿数据"},
    # 脏数据：公司名带后缀导致反查失败，但编号合法 —— 应按编号救回并告警
    {"device_id": "01-020200", "company": "某分公司(03-)", "type": "主机", "classification": "非涉密",
     "device_name": "编号权威测试机"},
]


def self_test():
    company_map, category_map, grade_map = build_master_maps(SELF_TEST_MASTERS)
    assert company_map == {"示例公司A": "01-", "示例公司B": "02-"}, company_map
    assert category_map == {"显示器": "01", "主机": "02"}, category_map
    assert grade_map == {"非涉密": "00", "内部工作": "02"}, grade_map

    assert parse_device_code("01-010100", "01-", "01", "00") == 1
    assert parse_device_code("02-020202", "02-", "02", "02") == 2
    assert parse_device_code("01-011000", "01-", "01", "00") == 10
    assert parse_device_code("bad", "01-", "01", "00") is None

    rows, skips, warnings = [], Counter(), []
    for dev in SELF_TEST_DEVICES:
        row, reason = map_device(dev, company_map, category_map, grade_map, warnings)
        if reason:
            skips[reason] += 1
        else:
            rows.append(row)

    assert len(rows) == 3, rows  # 脏公司名那条按编号救回
    assert skips["bad_code_format"] == 1, skips  # 01-010999 尾号99非密级码
    assert any("公司" in w[1] for w in warnings), warnings  # 脏公司名产生告警
    first, second, rescued = rows
    assert first["asset_code"] == "01-010100" and first["seq_no"] == 1
    assert first["company_code"] == "01-" and first["category_code"] == "01" and first["grade_code"] == "00"
    assert "ip_address" not in first and "mac_address" not in first  # 配置字段被裁剪
    assert second["usage_status"] == "报废" and second["scrap_reason"] == "到报废年限"
    assert second["scrap_date"] == "2026-01-01"
    assert rescued["asset_code"] == "01-020200" and rescued["company_code"] == "01-"  # 脏公司名按编号救回

    counters = build_counters(rows)
    assert counters == [("01-", "01", 2), ("01-", "02", 3), ("02-", "02", 3)], counters

    grades = build_grade_rows(grade_map)
    assert len(grades) == 4 and grades[3][0] == "03" and grades[3][2] == 1, grades

    print("自检通过：码值映射 / 编号解析 / 字段裁剪 / 报废继承 / 计数器 / 四档密级 全部正确。")
    return True


# ---------------------------------------------------------------------------
# 读库 / 写库
# ---------------------------------------------------------------------------

def fetch_source(conn):
    with conn.cursor() as cur:
        cur.execute("SELECT id, code, name, remark, fixed_assets_code, parent_id FROM sys_master")
        masters = cur.fetchall()
        cur.execute("SELECT * FROM devices")
        devices = cur.fetchall()
    return masters, devices


def preview(company_rows, category_rows, grade_rows, asset_rows, skips, counters, warnings=None):
    print("=== 迁移预览（只读，未写入）===")
    print(f"公司码值：{len(company_rows)} 条")
    print(f"分类码值：{len(category_rows)} 条")
    print(f"密级档位：{len(grade_rows)} 条（含 Assets 特有的 03 档）")
    print(f"资产台账：{len(asset_rows)} 条可迁")
    if warnings:
        print(f"中文名与编号不一致（以编号为准，共 {len(warnings)} 处）：")
        for did, msg in warnings[:20]:
            print(f"  - {did}：{msg}")
        if len(warnings) > 20:
            print(f"  - …… 其余 {len(warnings) - 20} 处省略")
    if skips:
        print("跳过明细：")
        for reason, n in sorted(skips.items()):
            print(f"  - {SKIP_REASON.get(reason, reason)}：{n} 条")
    print("计数器初始化：")
    for c, cat, nxt in counters:
        print(f"  - {c}{cat} → next_seq={nxt}")
    if asset_rows:
        print("资产样例（前 3 条）：")
        for a in asset_rows[:3]:
            print(f"  - {a['asset_code']} | {a['asset_name']} | {a['company_code']}{a['category_code']}"
                  f" | 序号{a['seq_no']} | 密级{a['grade_code']} | {a['usage_status']}")


def apply_migration(conn, company_rows, category_rows, grade_rows, asset_rows, counters):
    """事务写入 assets 库；INSERT IGNORE 保证幂等。"""
    with conn.cursor() as cur:
        for code, name, locked in company_rows:
            cur.execute(
                "INSERT IGNORE INTO asset_company (company_code, company_name, code_locked) VALUES (%s,%s,%s)",
                (code, name, locked),
            )
        for code, name, locked in category_rows:
            cur.execute(
                "INSERT IGNORE INTO asset_category (category_code, category_name, code_locked) VALUES (%s,%s,%s)",
                (code, name, locked),
            )
        for code, name, need_secret, locked in grade_rows:
            cur.execute(
                "INSERT IGNORE INTO asset_grade (grade_code, grade_name, need_secret_level, code_locked) VALUES (%s,%s,%s,%s)",
                (code, name, need_secret, locked),
            )
        cols = ("asset_code", "company_code", "category_code", "seq_no", "grade_code", "secret_level",
                "asset_name", "model", "vendor", "responsible_person", "department", "usage_status",
                "scrap_reason", "scrap_date", "serial_number", "location", "remark")
        sql = (
            f"INSERT IGNORE INTO asset ({','.join(cols)}) "
            f"VALUES ({','.join(['%s'] * len(cols))})"
        )
        for a in asset_rows:
            cur.execute(sql, tuple(a[c] for c in cols))
        for code, cat, nxt in counters:
            cur.execute(
                "INSERT INTO asset_code_seq (company_code, category_code, next_seq) VALUES (%s,%s,%s) "
                "ON DUPLICATE KEY UPDATE next_seq = GREATEST(next_seq, VALUES(next_seq))",
                (code, cat, nxt),
            )
    conn.commit()
    print(f"迁移完成：公司 {len(company_rows)} / 分类 {len(category_rows)} / 密级 {len(grade_rows)} / "
          f"资产 {len(asset_rows)} / 计数器 {len(counters)}。")


def main():
    ap = argparse.ArgumentParser(description="CMDB → Assets 存量固定资产离线迁移")
    ap.add_argument("--self-test", action="store_true", help="内置自检，不连库")
    ap.add_argument("--dry-run", action="store_true", help="连库只读预览（默认）")
    ap.add_argument("--apply", action="store_true", help="实际写入 assets 库")
    ap.add_argument("--cmdb-dsn", default=os.environ.get("CMDB_DSN", ""), help="CMDB DSN")
    ap.add_argument("--assets-dsn", default=os.environ.get("ASSETS_DSN", ""), help="Assets DSN")
    args = ap.parse_args()

    if args.self_test:
        self_test()
        return 0

    if not args.apply:
        args.dry_run = True

    if not args.cmdb_dsn or not args.assets_dsn:
        ap.error("需要 --cmdb-dsn 与 --assets-dsn（或环境变量 CMDB_DSN / ASSETS_DSN）")

    cmdb = assets = None
    try:
        cmdb = connect(args.cmdb_dsn)
        masters, devices = fetch_source(cmdb)
        company_map, category_map, grade_map = build_master_maps(masters)

        asset_rows, skips, warnings = [], Counter(), []
        for dev in devices:
            row, reason = map_device(dev, company_map, category_map, grade_map, warnings)
            if reason:
                skips[reason] += 1
            else:
                asset_rows.append(row)

        company_rows = build_company_rows(company_map)
        category_rows = build_category_rows(category_map)
        grade_rows = build_grade_rows(grade_map)
        counters = build_counters(asset_rows)

        preview(company_rows, category_rows, grade_rows, asset_rows, skips, counters, warnings)

        if args.apply:
            assets = connect(args.assets_dsn)
            apply_migration(assets, company_rows, category_rows, grade_rows, asset_rows, counters)
        else:
            print("\n当前为 dry-run，未写入。确认无误后加 --apply 执行。")
        return 0
    except Exception as e:
        print(f"迁移失败：{e}", file=sys.stderr)
        return 1
    finally:
        if cmdb:
            cmdb.close()
        if assets:
            assets.close()


if __name__ == "__main__":
    sys.exit(main())
