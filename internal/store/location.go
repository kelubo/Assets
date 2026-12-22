package store

import (
	"database/sql"
	"fmt"
	"strings"
)

// Location 物理放置地点码值。
type Location struct {
	ID           int64  `json:"id"`
	LocationCode string `json:"location_code"`
	LocationName string `json:"location_name"`
	SortOrder    int    `json:"sort_order"`
	CodeLocked   bool   `json:"code_locked"`
}

// ListLocations 列出全部地点码值（按 sort_order, code 排序）。
func (s *Store) ListLocations() ([]Location, error) {
	rows, err := s.DB.Query(`SELECT id, location_code, location_name, sort_order, code_locked
		FROM asset_location ORDER BY sort_order, location_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		var l Location
		if err := rows.Scan(&l.ID, &l.LocationCode, &l.LocationName, &l.SortOrder, &l.CodeLocked); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CreateLocation 新增地点码值。
func (s *Store) CreateLocation(code, name string, sortOrder int) (int64, error) {
	code, name = strings.TrimSpace(code), strings.TrimSpace(name)
	if code == "" || name == "" {
		return 0, fmt.Errorf("地点码与地点名称均不能为空")
	}
	res, err := s.DB.Exec(`INSERT INTO asset_location (location_code, location_name, sort_order) VALUES (?, ?, ?)`, code, name, sortOrder)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateLocation 修改地点码值。已锁定拒绝。
func (s *Store) UpdateLocation(id int64, code, name string, sortOrder int) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	if err := tx.QueryRow("SELECT code_locked FROM asset_location WHERE id=?", id).Scan(&locked); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("地点不存在")
		}
		return err
	}
	if locked {
		return ErrLocked
	}
	if _, err := tx.Exec(`UPDATE asset_location SET location_code=?, location_name=?, sort_order=? WHERE id=?`, code, name, sortOrder, id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteLocation 删除地点码值。已锁定或已被资产引用则拒绝。
func (s *Store) DeleteLocation(id int64) error {
	return s.deleteDictValue("asset_location", "location_name", "asset", "location", id)
}

// LockLocation 锁定地点码值（不可再改名/删除）。
func (s *Store) LockLocation(id int64) error {
	_, err := s.DB.Exec("UPDATE asset_location SET code_locked=1 WHERE id=?", id)
	return err
}

// deleteDictValue 通用码值删除校验：锁定或已被资产引用则拒绝。
// 与 deleteCodeValue 的区别：码值表的 code 列与 asset 的引用列可能不同名（如地点的 location_name）。
func (s *Store) deleteDictValue(dictTable, dictColumn, assetTable, assetColumn string, id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	var code string
	if err := tx.QueryRow(fmt.Sprintf("SELECT %s, code_locked FROM %s WHERE id=?", dictColumn, dictTable), id).Scan(&code, &locked); err != nil {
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
	if _, err := tx.Exec(fmt.Sprintf("DELETE FROM %s WHERE id=?", dictTable), id); err != nil {
		return err
	}
	return tx.Commit()
}
