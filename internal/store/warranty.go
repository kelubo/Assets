package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Warranty 硬件维保（保外）到期台账。
//
// 定位：登记服务器/网络/存储等设备的原厂维保到期日，保外前邮件告警。
// asset_code 填固定资产编号，便于与资产台账关联。
type Warranty struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`           // 设备名称
	DeviceType    *string `json:"device_type"`    // 设备类型（服务器/网络/存储/其他）
	Vendor        *string `json:"vendor"`         // 原厂/供应商
	AssetCode     *string `json:"asset_code"`     // 资产编号（关联资产台账）
	SerialNo      *string `json:"serial_no"`      // 序列号/SN
	BuyDate       *string `json:"buy_date"`       // 购买日期 yyyy-MM-dd
	WarrantyStart *string `json:"warranty_start"` // 保外起始 yyyy-MM-dd
	WarrantyEnd   *string `json:"warranty_end"`   // 维保到期（保外）日期，告警基准
	OwnerEmail    *string `json:"owner_email"`    // 告警收件邮箱，逗号分隔
	RemindDays    *int    `json:"remind_days"`    // 提前告警天数
	LastAlertDate *string `json:"last_alert_date"` // 最近告警日期 yyyy-MM-dd
	Remark        *string `json:"remark"`         // 备注
	DaysLeft      *string `json:"days_left"`      // 剩余天数（列表计算，非表字段）
	CreateTime    *string `json:"create_time"`
	UpdateTime    *string `json:"update_time"`
}

// NewWarrantyInput 新增/编辑维保入参（空串表示未填，落库为 NULL）。
type NewWarrantyInput struct {
	Name          string
	DeviceType    string
	Vendor        string
	AssetCode     string
	SerialNo      string
	BuyDate       string
	WarrantyStart string
	WarrantyEnd   string
	OwnerEmail    string
	RemindDays    *int
	Remark        string
}

const warrantyColumns = "id, name, device_type, vendor, asset_code, serial_no, buy_date, " +
	"warranty_start, warranty_end, owner_email, remind_days, last_alert_date, remark, create_time, update_time"

func scanWarranty(scan func(dest ...any) error) (*Warranty, error) {
	var w Warranty
	var deviceType, vendor, assetCode, serialNo, buyDate, warrantyStart sql.NullString
	var warrantyEnd, ownerEmail, lastAlertDate, remark, createTime, updateTime sql.NullString
	var remindDays sql.NullInt64
	if err := scan(&w.ID, &w.Name, &deviceType, &vendor, &assetCode, &serialNo, &buyDate,
		&warrantyStart, &warrantyEnd, &ownerEmail, &remindDays, &lastAlertDate,
		&remark, &createTime, &updateTime); err != nil {
		return nil, err
	}
	sptr := func(v sql.NullString) *string {
		if !v.Valid {
			return nil
		}
		s := v.String
		return &s
	}
	iptr := func(v sql.NullInt64) *int {
		if !v.Valid {
			return nil
		}
		i := int(v.Int64)
		return &i
	}
	w.DeviceType, w.Vendor, w.AssetCode = sptr(deviceType), sptr(vendor), sptr(assetCode)
	w.SerialNo, w.BuyDate, w.WarrantyStart = sptr(serialNo), sptr(buyDate), sptr(warrantyStart)
	w.WarrantyEnd, w.OwnerEmail, w.LastAlertDate = sptr(warrantyEnd), sptr(ownerEmail), sptr(lastAlertDate)
	w.Remark, w.CreateTime, w.UpdateTime = sptr(remark), sptr(createTime), sptr(updateTime)
	w.RemindDays = iptr(remindDays)
	return &w, nil
}

// ListWarranties 全量查询，按保外日期升序。
func (s *Store) ListWarranties() ([]Warranty, error) {
	rows, err := s.DB.Query("SELECT " + warrantyColumns + " FROM warranty_info ORDER BY warranty_end ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Warranty{}
	for rows.Next() {
		w, err := scanWarranty(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, *w)
	}
	return out, rows.Err()
}

// GetWarranty 按 id 查询。
func (s *Store) GetWarranty(id int64) (*Warranty, error) {
	row := s.DB.QueryRow("SELECT "+warrantyColumns+" FROM warranty_info WHERE id = ?", id)
	w, err := scanWarranty(row.Scan)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sql.ErrNoRows
		}
		return nil, err
	}
	return w, nil
}

func nullStr(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}

// InsertWarranty 新增，返回自增 id。
func (s *Store) InsertWarranty(in NewWarrantyInput) (int64, error) {
	now := time.Now().Format("2006-01-02 15:04:05")
	res, err := s.DB.Exec(
		`INSERT INTO warranty_info
		 (name, device_type, vendor, asset_code, serial_no, buy_date, warranty_start, warranty_end,
		  owner_email, remind_days, last_alert_date, remark, create_time, update_time)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		in.Name, nullStr(in.DeviceType), nullStr(in.Vendor), nullStr(in.AssetCode),
		nullStr(in.SerialNo), nullStr(in.BuyDate), nullStr(in.WarrantyStart), nullStr(in.WarrantyEnd),
		nullStr(in.OwnerEmail), in.RemindDays, nil, nullStr(in.Remark), now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateWarranty 按 id 动态更新非空字段（nil/空串跳过，支持清空）。
func (s *Store) UpdateWarranty(id int64, in NewWarrantyInput) error {
	sets, args := []string{}, []any{}
	set := func(col string, v any) {
		sets = append(sets, col+" = ?")
		args = append(args, v)
	}
	if in.Name != "" {
		set("name", in.Name)
	}
	set("device_type", nullStr(in.DeviceType))
	set("vendor", nullStr(in.Vendor))
	set("asset_code", nullStr(in.AssetCode))
	set("serial_no", nullStr(in.SerialNo))
	set("buy_date", nullStr(in.BuyDate))
	set("warranty_start", nullStr(in.WarrantyStart))
	set("warranty_end", nullStr(in.WarrantyEnd))
	set("owner_email", nullStr(in.OwnerEmail))
	if in.RemindDays != nil {
		set("remind_days", *in.RemindDays)
	}
	set("remark", nullStr(in.Remark))
	if len(sets) == 0 {
		return nil
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	set("update_time", now)
	args = append(args, id)
	_, err := s.DB.Exec("UPDATE warranty_info SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...)
	return err
}

// DeleteWarranty 按 id 删除。
func (s *Store) DeleteWarranty(id int64) error {
	_, err := s.DB.Exec("DELETE FROM warranty_info WHERE id = ?", id)
	return err
}

// SetLastAlertDate 回写最近告警日期（告警发送成功后调用）。
func (s *Store) SetLastAlertDate(id int64, day string) error {
	_, err := s.DB.Exec("UPDATE warranty_info SET last_alert_date = ?, update_time = NOW() WHERE id = ?", day, id)
	return err
}
