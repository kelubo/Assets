package store

import (
	"database/sql"
	"fmt"
	"strings"
)

// assetSelect 单条查询共用的列清单（与 Asset 结构体字段一致）。
const assetSelect = `SELECT id, asset_code, company_code, category_code, seq_no, grade_code, secret_level,
	asset_name, model, vendor, responsible_person, department, usage_status,
	scrap_reason, scrap_date, serial_number, location, remark FROM asset`

// assetEditableFields 允许通过变更接口修改的台账字段（白名单）。
// 编号/公司码/分类码/密级码/法定密级/报废信息/序号 均不在内——建档锁定或走专用接口。
var assetEditableFields = []string{
	"asset_name", "model", "vendor", "responsible_person", "department",
	"serial_number", "location", "remark", "usage_status",
}

var assetEditableSet = func() map[string]bool {
	m := make(map[string]bool, len(assetEditableFields))
	for _, f := range assetEditableFields {
		m[f] = true
	}
	return m
}()

// GetAssetByID 按主键查单条资产。
func (s *Store) GetAssetByID(id int64) (Asset, error) {
	return scanAsset(s.DB.QueryRow(assetSelect+" WHERE id=?", id))
}

// GetAssetByCode 按固定资产编号查单条资产（CMDB 实时读台账回显用）。
func (s *Store) GetAssetByCode(code string) (Asset, error) {
	return scanAsset(s.DB.QueryRow(assetSelect+" WHERE asset_code=?", strings.TrimSpace(code)))
}

func scanAsset(row *sql.Row) (Asset, error) {
	var a Asset
	err := row.Scan(&a.ID, &a.AssetCode, &a.CompanyCode, &a.CategoryCode, &a.SeqNo,
		&a.GradeCode, &a.SecretLevel, &a.AssetName, &a.Model, &a.Vendor,
		&a.ResponsiblePerson, &a.Department, &a.UsageStatus, &a.ScrapReason,
		&a.ScrapDate, &a.SerialNumber, &a.Location, &a.Remark)
	return a, err
}

// ChangeLog 资产变更审计记录。
type ChangeLog struct {
	ID         int64   `json:"id"`
	AssetCode  string  `json:"asset_code"`
	FieldName  string  `json:"field_name"`
	OldValue   *string `json:"old_value"`
	NewValue   *string `json:"new_value"`
	Operator   *string `json:"operator"`
	ChangeTime string  `json:"change_time"`
}

// UpdateAsset 修改台账可变字段，逐字段记审计（仅记录真正变化的字段）。
// changes 的 key 必须是 assetEditableFields 白名单内字段；value 为 nil 表示不修改该字段。
// 编号/公司码/分类码/密级码/报废信息不可通过本接口修改。
func (s *Store) UpdateAsset(id int64, changes map[string]*string, operator string) error {
	// 1. 过滤白名单 + 校验
	valid := make(map[string]*string)
	for k, v := range changes {
		if !assetEditableSet[k] || v == nil {
			continue
		}
		newVal := strings.TrimSpace(*v)
		if k == "asset_name" && newVal == "" {
			return fmt.Errorf("资产名称不能为空")
		}
		if k == "usage_status" && newVal != "在用" && newVal != "闲置" {
			return fmt.Errorf("使用状态只允许「在用/闲置」，报废请走报废接口")
		}
		valid[k] = &newVal
	}
	if len(valid) == 0 {
		return fmt.Errorf("没有可更新的字段")
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 2. 读旧值（FOR UPDATE 防并发覆盖）
	old, err := readAssetEditable(tx, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("资产不存在")
		}
		return err
	}

	// 3. 逐字段比对，生成 SET 子句 + 审计记录（按固定顺序，保证可复现）
	var sets []string
	var args []any
	for _, field := range assetEditableFields {
		nv, ok := valid[field]
		if !ok {
			continue
		}
		oldVal := old[field]
		newVal := *nv
		if oldVal == newVal {
			continue
		}
		sets = append(sets, field+"=?")
		args = append(args, nullable(newVal))
		if _, err := tx.Exec(
			`INSERT INTO asset_change_log (asset_code, field_name, old_value, new_value, operator)
			 VALUES (?, ?, ?, ?, ?)`,
			old["asset_code"], field, nullable(oldVal), nullable(newVal), nullable(operator),
		); err != nil {
			return err
		}
	}
	if len(sets) == 0 {
		return nil // 全部字段值未变，无操作
	}

	// 4. 执行更新
	args = append(args, id)
	if _, err := tx.Exec("UPDATE asset SET "+strings.Join(sets, ",")+" WHERE id=?", args...); err != nil {
		return err
	}
	return tx.Commit()
}

// readAssetEditable 读取资产编号 + 全部可编辑字段的旧值，用 sql.NullString 承接 NULL。
func readAssetEditable(tx *sql.Tx, id int64) (map[string]string, error) {
	cols := []string{"asset_code"}
	cols = append(cols, assetEditableFields...)
	placeholders := make([]string, len(cols))
	for i := range cols {
		placeholders[i] = "?"
	}
	query := "SELECT " + strings.Join(cols, ",") + " FROM asset WHERE id=?" + " FOR UPDATE"
	row := tx.QueryRow(query, id)

	vals := make([]sql.NullString, len(cols))
	dst := make([]any, len(cols))
	for i := range vals {
		dst[i] = &vals[i]
	}
	if err := row.Scan(dst...); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(cols))
	for i, c := range cols {
		if vals[i].Valid {
			out[c] = vals[i].String
		} else {
			out[c] = ""
		}
	}
	return out, nil
}

// ListChangeLogs 列出某资产的变更审计（按时间倒序，最多 limit 条）。
func (s *Store) ListChangeLogs(assetCode string, limit int) ([]ChangeLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	query := `SELECT id, asset_code, field_name, old_value, new_value, operator, change_time
		FROM asset_change_log`
	args := []any{}
	if strings.TrimSpace(assetCode) != "" {
		query += " WHERE asset_code=?"
		args = append(args, strings.TrimSpace(assetCode))
	}
	query += " ORDER BY change_time DESC, id DESC LIMIT ?"
	args = append(args, limit)

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChangeLog{}
	for rows.Next() {
		var c ChangeLog
		if err := rows.Scan(&c.ID, &c.AssetCode, &c.FieldName, &c.OldValue, &c.NewValue, &c.Operator, &c.ChangeTime); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
