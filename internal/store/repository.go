package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ErrLocked 码值已建档锁定，不可修改。
var ErrLocked = errors.New("码值已建档锁定，不可修改")

// ErrInUse 码值已被资产引用，不可删除。
var ErrInUse = errors.New("码值已被资产引用，不可删除")

// ErrHasChildren 树节点有子节点，不可删除。
var ErrHasChildren = errors.New("该节点有子节点，请先删除子节点")

// Company 公司码值。
type Company struct {
	ID          int64  `json:"id"`
	CompanyCode string `json:"company_code"`
	CompanyName string `json:"company_name"`
	CodeLocked  bool   `json:"code_locked"`
}

// Category 资产分类码值。
type Category struct {
	ID           int64  `json:"id"`
	CategoryCode string `json:"category_code"`
	CategoryName string `json:"category_name"`
	ParentID     *int64 `json:"parent_id"`
	CodeLocked   bool   `json:"code_locked"`
}

// Grade 密级档位码值。
type Grade struct {
	ID              int64  `json:"id"`
	GradeCode       string `json:"grade_code"`
	GradeName       string `json:"grade_name"`
	NeedSecretLevel bool   `json:"need_secret_level"`
	CodeLocked      bool   `json:"code_locked"`
}

// Asset 资产主表记录。
type Asset struct {
	ID                int64   `json:"id"`
	AssetCode         string  `json:"asset_code"`
	CompanyCode       string  `json:"company_code"`
	CategoryCode      string  `json:"category_code"`
	SeqNo             int     `json:"seq_no"`
	GradeCode         string  `json:"grade_code"`
	SecretLevel       *string `json:"secret_level"`
	AssetName         string  `json:"asset_name"`
	Model             *string `json:"model"`
	Vendor            *string `json:"vendor"`
	ResponsiblePerson *string `json:"responsible_person"`
	Department        *string `json:"department"`
	UsageStatus       string  `json:"usage_status"`
	ScrapReason       *string `json:"scrap_reason"`
	ScrapDate         *string `json:"scrap_date"`
	SerialNumber      *string `json:"serial_number"`
	Location          *string `json:"location"`
	Remark            *string `json:"remark"`
}

// NewAssetInput 新增资产入参。编号由生成器产生，不由调用方提供。
type NewAssetInput struct {
	CompanyCode       string
	CategoryCode      string
	GradeCode         string
	SecretLevel       string
	AssetName         string
	Model             string
	Vendor            string
	ResponsiblePerson string
	Department        string
	SerialNumber      string
	Location          string
	Remark            string
}

// ListCompanies 列出全部公司码值。
func (s *Store) ListCompanies() ([]Company, error) {
	rows, err := s.DB.Query("SELECT id, company_code, company_name, code_locked FROM asset_company ORDER BY company_code")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Company{}
	for rows.Next() {
		var c Company
		if err := rows.Scan(&c.ID, &c.CompanyCode, &c.CompanyName, &c.CodeLocked); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCompany 新增公司码值。新建时可填码值，保存后由业务决定锁定。
func (s *Store) CreateCompany(code, name string) (int64, error) {
	code, name = strings.TrimSpace(code), strings.TrimSpace(name)
	if code == "" || name == "" {
		return 0, fmt.Errorf("公司码与公司名称均不能为空")
	}
	res, err := s.DB.Exec("INSERT INTO asset_company (company_code, company_name) VALUES (?, ?)", code, name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// LockCompany 锁定公司码值，锁定后不可再改。
func (s *Store) LockCompany(id int64) error {
	_, err := s.DB.Exec("UPDATE asset_company SET code_locked=1 WHERE id=?", id)
	return err
}

// UpdateCompany 修改公司码值。已锁定的码值拒绝修改（含改码或改名）。
func (s *Store) UpdateCompany(id int64, code, name string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	if err := tx.QueryRow("SELECT code_locked FROM asset_company WHERE id=?", id).Scan(&locked); err != nil {
		return err
	}
	if locked {
		return ErrLocked
	}
	if _, err := tx.Exec("UPDATE asset_company SET company_code=?, company_name=? WHERE id=?", code, name, id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteCompany 删除公司码值。已锁定或已被资产引用则拒绝。
func (s *Store) DeleteCompany(id int64) error {
	return s.deleteCodeValue("asset_company", "company_code", "company_code", "asset", id)
}

// CreateCategory 新增资产分类码值。
func (s *Store) CreateCategory(code, name string, parentID *int64) (int64, error) {
	code, name = strings.TrimSpace(code), strings.TrimSpace(name)
	if code == "" || name == "" {
		return 0, fmt.Errorf("分类码与分类名称均不能为空")
	}
	res, err := s.DB.Exec("INSERT INTO asset_category (category_code, category_name, parent_id) VALUES (?, ?, ?)", code, name, parentID)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListCategories 列出全部分类码值。
func (s *Store) ListCategories() ([]Category, error) {
	rows, err := s.DB.Query("SELECT id, category_code, category_name, parent_id, code_locked FROM asset_category ORDER BY category_code")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.CategoryCode, &c.CategoryName, &c.ParentID, &c.CodeLocked); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpdateCategory 修改分类码值，已锁定拒绝。
func (s *Store) UpdateCategory(id int64, code, name string, parentID *int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	if err := tx.QueryRow("SELECT code_locked FROM asset_category WHERE id=?", id).Scan(&locked); err != nil {
		return err
	}
	if locked {
		return ErrLocked
	}
	if _, err := tx.Exec("UPDATE asset_category SET category_code=?, category_name=?, parent_id=? WHERE id=?", code, name, parentID, id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteCategory 删除分类码值，已锁定或已被引用拒绝。
func (s *Store) DeleteCategory(id int64) error {
	return s.deleteCodeValue("asset_category", "category_code", "category_code", "asset", id)
}

// ListGrades 列出密级四档。四档为固定语义，不提供增删改。
func (s *Store) ListGrades() ([]Grade, error) {
	rows, err := s.DB.Query("SELECT id, grade_code, grade_name, need_secret_level, code_locked FROM asset_grade ORDER BY grade_code")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Grade{}
	for rows.Next() {
		var g Grade
		if err := rows.Scan(&g.ID, &g.GradeCode, &g.GradeName, &g.NeedSecretLevel, &g.CodeLocked); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// InsertAsset 在给定事务中插入资产记录。编号与序号由生成器提供。
func (s *Store) InsertAsset(tx *sql.Tx, assetCode string, seqNo int, in NewAssetInput) (int64, error) {
	var secretLevel any
	if strings.TrimSpace(in.SecretLevel) != "" {
		secretLevel = strings.TrimSpace(in.SecretLevel)
	}
	res, err := tx.Exec(`INSERT INTO asset
		(asset_code, company_code, category_code, seq_no, grade_code, secret_level,
		 asset_name, model, vendor, responsible_person, department,
		 serial_number, location, remark)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		assetCode, in.CompanyCode, in.CategoryCode, seqNo, in.GradeCode, secretLevel,
		in.AssetName, nullable(in.Model), nullable(in.Vendor), nullable(in.ResponsiblePerson),
		nullable(in.Department), nullable(in.SerialNumber), nullable(in.Location), nullable(in.Remark),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListAssets 列出资产，可按状态过滤（status 为空表示全部）。
func (s *Store) ListAssets(status string) ([]Asset, error) {
	query := `SELECT id, asset_code, company_code, category_code, seq_no, grade_code, secret_level,
		asset_name, model, vendor, responsible_person, department, usage_status,
		scrap_reason, scrap_date, serial_number, location, remark FROM asset`
	args := []any{}
	if strings.TrimSpace(status) != "" {
		query += " WHERE usage_status=?"
		args = append(args, strings.TrimSpace(status))
	}
	query += " ORDER BY id DESC"
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Asset{}
	for rows.Next() {
		var a Asset
		if err := rows.Scan(&a.ID, &a.AssetCode, &a.CompanyCode, &a.CategoryCode, &a.SeqNo,
			&a.GradeCode, &a.SecretLevel, &a.AssetName, &a.Model, &a.Vendor,
			&a.ResponsiblePerson, &a.Department, &a.UsageStatus, &a.ScrapReason,
			&a.ScrapDate, &a.SerialNumber, &a.Location, &a.Remark); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ScrapAsset 报废资产：只改状态与报废信息，不删除记录。仅允许从"在用/闲置"转报废。
func (s *Store) ScrapAsset(id int64, reason, scrapDate string) error {
	reason, scrapDate = strings.TrimSpace(reason), strings.TrimSpace(scrapDate)
	if reason == "" || scrapDate == "" {
		return fmt.Errorf("报废原因与报废日期均不能为空")
	}
	res, err := s.DB.Exec(
		"UPDATE asset SET usage_status='报废', scrap_reason=?, scrap_date=? WHERE id=? AND usage_status IN ('在用','闲置')",
		reason, scrapDate, id,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("资产不存在或当前状态不允许报废")
	}
	return nil
}

// deleteCodeValue 通用码值删除校验：锁定或已引用则拒绝。
func (s *Store) deleteCodeValue(codeTable, codeColumn, assetColumn, assetTable string, id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	var code string
	if err := tx.QueryRow(fmt.Sprintf("SELECT %s, code_locked FROM %s WHERE id=?", codeColumn, codeTable), id).Scan(&code, &locked); err != nil {
		return err
	}
	if locked {
		return ErrLocked
	}
	var used int
	if err := tx.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s=?", assetTable, assetColumn), code).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return ErrInUse
	}
	if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE id=?", codeTable), id); err != nil {
		return err
	}
	return tx.Commit()
}

// nullable 把空字符串转成 SQL NULL。
func nullable(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return s
}
