package store

import (
	"database/sql"
	"fmt"
	"strings"
)

// 厂商型号树节点类型。
const (
	NodeVendor      = "vendor"
	NodeProductLine = "product_line"
	NodeSeries      = "series"
	NodeModel       = "model"
)

// VendorModelNode 厂商型号树节点。
type VendorModelNode struct {
	ID         int64  `json:"id"`
	NodeType   string `json:"node_type"`
	NodeName   string `json:"node_name"`
	ParentID   int64  `json:"parent_id"`
	SortOrder  int    `json:"sort_order"`
	CodeLocked bool   `json:"code_locked"`
}

// validNodeType 校验节点类型合法性。
func validNodeType(t string) bool {
	switch t {
	case NodeVendor, NodeProductLine, NodeSeries, NodeModel:
		return true
	}
	return false
}

// ListVendorModels 列出全部厂商型号树节点（前端自己组装树）。
func (s *Store) ListVendorModels() ([]VendorModelNode, error) {
	rows, err := s.DB.Query(`SELECT id, node_type, node_name, parent_id, sort_order, code_locked
		FROM asset_vendor_model ORDER BY parent_id, sort_order, node_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VendorModelNode{}
	for rows.Next() {
		var n VendorModelNode
		if err := rows.Scan(&n.ID, &n.NodeType, &n.NodeName, &n.ParentID, &n.SortOrder, &n.CodeLocked); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CreateVendorModelNode 新增树节点。校验父节点存在、类型层级合法。
func (s *Store) CreateVendorModelNode(nodeType, name string, parentID int64, sortOrder int) (int64, error) {
	nodeType, name = strings.TrimSpace(nodeType), strings.TrimSpace(name)
	if !validNodeType(nodeType) {
		return 0, fmt.Errorf("非法节点类型：%s", nodeType)
	}
	if name == "" {
		return 0, fmt.Errorf("节点名称不能为空")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// 一级厂商 parent_id 必须为 0；其余必须有存在的父节点。
	if nodeType == NodeVendor {
		parentID = 0
	} else {
		if parentID <= 0 {
			return 0, fmt.Errorf("非厂商节点必须指定父节点")
		}
		var exists int
		if err := tx.QueryRow("SELECT COUNT(*) FROM asset_vendor_model WHERE id=?", parentID).Scan(&exists); err != nil {
			return 0, err
		}
		if exists == 0 {
			return 0, fmt.Errorf("父节点不存在")
		}
	}
	res, err := tx.Exec(`INSERT INTO asset_vendor_model (node_type, node_name, parent_id, sort_order)
		VALUES (?, ?, ?, ?)`, nodeType, name, parentID, sortOrder)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// UpdateVendorModelNode 修改树节点名称/排序。已锁定拒绝。
func (s *Store) UpdateVendorModelNode(id int64, name string, sortOrder int) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("节点名称不能为空")
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	if err := tx.QueryRow("SELECT code_locked FROM asset_vendor_model WHERE id=?", id).Scan(&locked); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("节点不存在")
		}
		return err
	}
	if locked {
		return ErrLocked
	}
	if _, err := tx.Exec("UPDATE asset_vendor_model SET node_name=?, sort_order=? WHERE id=?", name, sortOrder, id); err != nil {
		return err
	}
	return tx.Commit()
}

// LockVendorModelNode 锁定树节点（不可再改名/删除）。
func (s *Store) LockVendorModelNode(id int64) error {
	res, err := s.DB.Exec("UPDATE asset_vendor_model SET code_locked=1 WHERE id=?", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("节点不存在")
	}
	return nil
}

// DeleteVendorModelNode 删除树节点。已锁定/有子节点/已被资产引用则拒绝。
func (s *Store) DeleteVendorModelNode(id int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var locked bool
	var nodeType, name string
	if err := tx.QueryRow("SELECT code_locked, node_type, node_name FROM asset_vendor_model WHERE id=?", id).
		Scan(&locked, &nodeType, &name); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("节点不存在")
		}
		return err
	}
	if locked {
		return ErrLocked
	}
	var children int
	if err := tx.QueryRow("SELECT COUNT(*) FROM asset_vendor_model WHERE parent_id=?", id).Scan(&children); err != nil {
		return err
	}
	if children > 0 {
		return ErrHasChildren
	}
	// 型号名写入 asset.model，厂商名写入 asset.vendor；删前检查引用。
	var used int
	col := "model"
	if nodeType == NodeVendor {
		col = "vendor"
	}
	if err := tx.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM asset WHERE %s=?", col), name).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return ErrInUse
	}
	if _, err := tx.Exec("DELETE FROM asset_vendor_model WHERE id=?", id); err != nil {
		return err
	}
	return tx.Commit()
}
