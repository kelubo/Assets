// Package store 负责 Assets 数据库的连接与数据访问。
package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"assets/internal/config"
)

// Store 持有数据库连接池。所有数据仓库方法挂在其上。
type Store struct {
	DB *sql.DB
}

// Open 建立连接池并做一次 Ping 验证。
func Open(cfg config.MySQLConfig) (*Store, error) {
	if cfg.DSN == "" {
		return nil, fmt.Errorf("mysql.dsn 未配置")
	}
	db, err := sql.Open("mysql", cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	if cfg.MaxOpenConns > 0 {
		db.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		db.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(time.Duration(cfg.ConnMaxLifetime) * time.Minute)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	return &Store{DB: db}, nil
}

// Close 关闭连接池。
func (s *Store) Close() error {
	return s.DB.Close()
}
