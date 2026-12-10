// Package code 实现固定资产编号生成：公司码 + 分类码 + 序号 + 密级档位码。
package code

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// 合法密级档位（与 asset_grade 种子一致）。03 为涉密专用，需 secret_level。
var validGrades = map[string]bool{"00": true, "01": true, "02": true, "03": true}

// ErrNotFound 码值不存在。
var ErrNotFound = errors.New("码值不存在")

// Request 编号生成入参。
type Request struct {
	CompanyCode string // 公司码，如 01-
	CategoryCode string // 分类码，如 01
	GradeCode   string // 密级档位码，如 00
}

// Result 生成结果。
type Result struct {
	AssetCode string
	SeqNo     int
}

// Generator 编号生成器。序号取自 asset_code_seq 计数器，
// 调用方须在事务中调用 Generate 并在同一事务插入资产，避免撞号。
type Generator struct{}

// New 创建编号生成器（无状态，保留构造函数便于将来注入规则配置）。
func New() *Generator { return &Generator{} }

// Generate 在给定事务内生成编号。
// 流程：校验三段码存在 → SELECT next_seq FOR UPDATE → 取号 → 计数器 +1 → 拼接。
// 计数器记录不存在时插入首行（next_seq=1）。
func (g *Generator) Generate(tx *sql.Tx, req Request) (Result, error) {
	company := strings.TrimSpace(req.CompanyCode)
	category := strings.TrimSpace(req.CategoryCode)
	grade := strings.TrimSpace(req.GradeCode)

	if company == "" || category == "" || grade == "" {
		return Result{}, fmt.Errorf("公司码/分类码/密级码均不能为空")
	}
	if !validGrades[grade] {
		return Result{}, fmt.Errorf("非法密级档位码: %s", grade)
	}

	// 校验三段码在码值表中存在且未删除（码值表无删除接口，存在即可）。
	if err := exists(tx, "asset_company", "company_code", company); err != nil {
		return Result{}, fmt.Errorf("公司码 %s: %w", company, err)
	}
	if err := exists(tx, "asset_category", "category_code", category); err != nil {
		return Result{}, fmt.Errorf("分类码 %s: %w", category, err)
	}
	if err := exists(tx, "asset_grade", "grade_code", grade); err != nil {
		return Result{}, fmt.Errorf("密级码 %s: %w", grade, err)
	}

	// 行锁取号：同一 (company, category) 的并发事务在此串行等待。
	var nextSeq int
	err := tx.QueryRow(
		"SELECT next_seq FROM asset_code_seq WHERE company_code=? AND category_code=? FOR UPDATE",
		company, category,
	).Scan(&nextSeq)

	if errors.Is(err, sql.ErrNoRows) {
		// 首次取号：插入计数器起始行，再重新取（INSERT IGNORE 防并发重复插入）。
		if _, e := tx.Exec(
			"INSERT IGNORE INTO asset_code_seq (company_code, category_code, next_seq) VALUES (?, ?, 1)",
			company, category,
		); e != nil {
			return Result{}, fmt.Errorf("初始化序号计数器失败: %w", e)
		}
		if e := tx.QueryRow(
			"SELECT next_seq FROM asset_code_seq WHERE company_code=? AND category_code=? FOR UPDATE",
			company, category,
		).Scan(&nextSeq); e != nil {
			return Result{}, fmt.Errorf("读取序号计数器失败: %w", e)
		}
	} else if err != nil {
		return Result{}, fmt.Errorf("读取序号计数器失败: %w", err)
	}

	seq := nextSeq
	if _, err := tx.Exec(
		"UPDATE asset_code_seq SET next_seq=next_seq+1 WHERE company_code=? AND category_code=?",
		company, category,
	); err != nil {
		return Result{}, fmt.Errorf("递增序号计数器失败: %w", err)
	}

	seqText := fmt.Sprintf("%02d", seq) // 1–9 补零成 01–09；10 起 fmt 自然输出两位以上
	assetCode := company + category + seqText + grade
	return Result{AssetCode: assetCode, SeqNo: seq}, nil
}

// exists 校验码值存在。table/column 为内部固定常量拼接，不接收外部输入。
func exists(tx *sql.Tx, table, column, value string) error {
	var n int
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s=?", table, column)
	if err := tx.QueryRow(query, value).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// NeedSecretLevel 判断档位是否需填 secret_level（03=涉密专用）。
func NeedSecretLevel(gradeCode string) bool { return gradeCode == "03" }

// ValidSecretLevel 校验法定密级取值。空值在 03 档之外允许。
func ValidSecretLevel(level string) bool {
	switch strings.TrimSpace(level) {
	case "绝密", "机密", "秘密":
		return true
	}
	return false
}
