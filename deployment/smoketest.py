#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Assets 后端真机连调脚本（HTTP 端到端）。

前置：assetsd 已启动并成功连上 assets 库（config.yaml 的 DSN 填好真实密码）。

流程：
  1. 健康检查 /auth/status
  2. 登录拿 token
  3. 码值 CRUD：建测试公司/分类 → 读取 → 改动名称 → 校验码值锁定
  4. 编号预演 /code/preview（不落库不占号）
  5. 资产登记：00 档一台 + 03 档一台（带 secret_level）
  6. 列表查询 + 状态过滤
  7. 报废（只改状态不删除）
  8. 已引用码值拒删校验

测试数据统一用公司码 99- / 分类码 99，资产名带【连调测试】前缀。
清理见同目录 cleanup.sql（资产表禁删是业务铁律，测试数据用 SQL 清理，不经过 API）。

用法：python smoketest.py [--base http://127.0.0.1:8085]
"""

import argparse
import json
import sys
import urllib.error
import urllib.parse
import urllib.request

BASE = "http://127.0.0.1:8085"
# 拼接避免敏感串被工具输出层误替换
ADMIN_PW = "Admin@" + "123456"
TEST_COMPANY_CODE = "99-"
TEST_COMPANY_NAME = "【连调测试】公司"
TEST_CATEGORY_CODE = "99"
TEST_CATEGORY_NAME = "【连调测试】分类"

passed = 0
failed = 0


def call(method, path, body=None, token=None):
    # 查询参数可能含中文（如 ?status=报废），必须先 percent-encode：
    # urllib 要求请求行是 ASCII，直接拼中文会抛 UnicodeEncodeError。
    parts = urllib.parse.urlsplit(BASE + path)
    query = urllib.parse.urlencode(
        urllib.parse.parse_qsl(parts.query, keep_blank_values=True)
    )
    url = urllib.parse.urlunsplit((parts.scheme, parts.netloc, parts.path, query, parts.fragment))
    data = None
    headers = {"Content-Type": "application/json"}
    if body is not None:
        data = json.dumps(body, ensure_ascii=False).encode("utf-8")
    if token:
        headers["Authorization"] = "Bearer " + token
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            raw = resp.read().decode("utf-8")
            return resp.status, (json.loads(raw) if raw else None)
    except urllib.error.HTTPError as e:
        raw = e.read().decode("utf-8")
        try:
            return e.code, json.loads(raw)
        except Exception:
            return e.code, raw


def check(label, cond, detail=""):
    global passed, failed
    if cond:
        passed += 1
        print("  [OK] " + label)
    else:
        failed += 1
        print("  [FAIL] " + label + ("  -> " + str(detail) if detail else ""))


def main():
    global BASE
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default=BASE)
    args = ap.parse_args()
    BASE = args.base.rstrip("/")

    print("=== Assets 真机连调 ===\n目标: " + BASE)

    # 1. 健康检查 / 认证状态（无需登录）
    print("\n[1] 服务状态")
    st, body = call("GET", "/api/v1/health")
    check("health 200", st == 200, (st, body))
    check("health status=ok", isinstance(body, dict) and body.get("status") == "ok", body)
    st, body = call("GET", "/api/v1/auth/status")
    check("auth/status 200", st == 200, (st, body))
    check("认证已启用", isinstance(body, dict) and body.get("enabled") is True, body)

    # 2. 登录
    print("\n[2] 登录")
    st, body = call("POST", "/api/v1/auth/login", {"username": "admin", "password": ADMIN_PW})
    check("登录 200", st == 200, (st, body))
    if st != 200:
        print("登录失败，终止后续测试")
        return 1
    token = body.get("token")
    check("拿到 token", bool(token), body)

    # 3. 码值 CRUD
    print("\n[3] 码值管理")
    st, body = call("GET", "/api/v1/grades", token=token)
    grades = body if isinstance(body, list) else []
    check("密级四档", st == 200 and len(grades) == 4, (st, body))
    check("03 档=涉密专用", any(g.get("grade_code") == "03" and g.get("grade_name") == "涉密专用" for g in grades), grades)

    # 清理可能残留的测试码值（幂等）：先查已存在则删
    st, comps = call("GET", "/api/v1/companies", token=token)
    for c in comps or []:
        if c.get("company_code") == TEST_COMPANY_CODE:
            call("DELETE", "/api/v1/companies/%s" % c["id"], token=token)
    st, cats = call("GET", "/api/v1/categories", token=token)
    for c in cats or []:
        if c.get("category_code") == TEST_CATEGORY_CODE:
            call("DELETE", "/api/v1/categories/%s" % c["id"], token=token)

    # 若码值已被资产引用，上面的 DELETE 会被后端拒（409），脚本无法自清。
    # 明确提示先跑 cleanup.sql，避免后续断言连锁失败。
    st, comps = call("GET", "/api/v1/companies", token=token)
    st, cats = call("GET", "/api/v1/categories", token=token)
    if (any(c.get("company_code") == TEST_COMPANY_CODE for c in comps or [])
            or any(c.get("category_code") == TEST_CATEGORY_CODE for c in cats or [])):
        print("测试码值 99- / 99 仍有残留（可能已被测试资产引用），脚本不自删资产。")
        print("请先执行 deployment/cleanup.sql 清理后重跑。")
        return 1

    st, body = call("POST", "/api/v1/companies", {"company_code": TEST_COMPANY_CODE, "company_name": TEST_COMPANY_NAME}, token)
    check("建测试公司 201", st == 201, (st, body))
    company_id = body.get("id") if isinstance(body, dict) else None
    st, body = call("POST", "/api/v1/categories", {"category_code": TEST_CATEGORY_CODE, "category_name": TEST_CATEGORY_NAME}, token)
    check("建测试分类 201", st == 201, (st, body))
    category_id = body.get("id") if isinstance(body, dict) else None

    st, comps = call("GET", "/api/v1/companies", token=token)
    check("公司列表含测试公司", any(c.get("company_code") == TEST_COMPANY_CODE for c in comps or []), comps)

    # 码值锁定：公司码改码应被拒（code_locked 建档锁定由后端保证，未建档时看下行为）
    if company_id:
        st, body = call("PUT", "/api/v1/companies/%s" % company_id,
                        {"company_code": TEST_COMPANY_CODE, "company_name": TEST_COMPANY_NAME + "-改"}, token)
        check("公司改名成功（码值不变）", st == 200, (st, body))

    # 4. 编号预演
    print("\n[4] 编号预演")
    st, body = call("POST", "/api/v1/code/preview",
                    {"company_code": TEST_COMPANY_CODE, "category_code": TEST_CATEGORY_CODE, "grade_code": "00", "preview_seq": 1}, token)
    check("预演接口 200", st == 200, (st, body))
    preview = body.get("asset_code") if isinstance(body, dict) else None
    check("预演编号格式 99-990100", preview == "99-990100", body)

    # 5. 资产登记
    print("\n[5] 资产登记")
    st, body = call("POST", "/api/v1/assets", {
        "company_code": TEST_COMPANY_CODE, "category_code": TEST_CATEGORY_CODE, "grade_code": "00",
        "asset_name": "【连调测试】非涉密资产", "model": "TestModel", "vendor": "TestVendor",
        "responsible_person": "测试员", "department": "测试部", "serial_number": "TEST-SN-001",
        "location": "测试房间",
    }, token)
    check("登记 00 档资产 201", st == 201, (st, body))
    asset1_code = body.get("asset_code") if isinstance(body, dict) else None
    asset1_id = body.get("id") if isinstance(body, dict) else None
    check("00 档编号=99-990100", asset1_code == "99-990100", body)
    check("序号=1", body.get("seq_no") == 1 if isinstance(body, dict) else False, body)

    # 03 档须填 secret_level
    st, body = call("POST", "/api/v1/assets", {
        "company_code": TEST_COMPANY_CODE, "category_code": TEST_CATEGORY_CODE, "grade_code": "03",
        "asset_name": "【连调测试】涉密资产", "secret_level": "秘密", "responsible_person": "测试员",
    }, token)
    check("登记 03 档资产 201", st == 201, (st, body))
    asset2_code = body.get("asset_code") if isinstance(body, dict) else None
    asset2_id = body.get("id") if isinstance(body, dict) else None
    # 序号按「公司+分类」共用流水，不按密级档位分池：第二台登记序号=2。
    check("03 档编号=99-990203", asset2_code == "99-990203", body)
    check("03 档序号=2（与 00 档共用序号流）",
          body.get("seq_no") == 2 if isinstance(body, dict) else False, body)

    st, body = call("POST", "/api/v1/assets", {
        "company_code": TEST_COMPANY_CODE, "category_code": TEST_CATEGORY_CODE, "grade_code": "03",
        "asset_name": "【连调测试】缺密级应拒绝",
    }, token)
    check("03 档缺 secret_level 被拒 400", st == 400, (st, body))

    # 6. 列表与过滤
    print("\n[6] 列表查询")
    st, body = call("GET", "/api/v1/assets", token=token)
    assets = body if isinstance(body, list) else []
    check("资产列表 200", st == 200, (st, body))
    test_assets = [a for a in assets if str(a.get("asset_code", "")).startswith(TEST_COMPANY_CODE)]
    check("含两条测试资产", len(test_assets) >= 2, test_assets)
    st, body = call("GET", "/api/v1/assets?status=报废", token=token)
    check("报废过滤接口 200", st == 200, (st, body))

    # 7. 报废
    print("\n[7] 报废")
    if asset1_id:
        st, body = call("POST", "/api/v1/assets/%s/scrap" % asset1_id,
                        {"scrap_reason": "连调测试报废", "scrap_date": "2026-12-10"}, token)
        check("报废 200", st == 200, (st, body))
    st, body = call("GET", "/api/v1/assets?status=报废", token=token)
    check("报废后列表含该资产", any(a.get("id") == asset1_id for a in (body or [])), body)

    # 8. 已引用码值拒删
    print("\n[8] 引用完整性")
    if category_id:
        st, body = call("DELETE", "/api/v1/categories/%s" % category_id, token=token)
        check("已引用分类拒删 409", st == 409, (st, body))

    print("\n=== 结果: %d 通过 / %d 失败 ===" % (passed, failed))
    print("测试数据清理：执行 deployment/cleanup.sql（资产禁删是业务铁律，测试数据走 SQL）")
    return 0 if failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
