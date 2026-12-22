// Package expiry 到期告警的共享判定逻辑。
//
// 域名/证书/合同等"有到期日的台账"共用同一套规则：
//   - 剩余天数按自然日计算（负数表示已过期）
//   - 剩余天数 ≤ remind_days 才进入告警区间
//   - 命中固定提醒节点（30/14/7/3/1/0 天）各提醒一次，过期后每天提醒
//   - last_alert_date 为今天的跳过（当日去重）
package expiry

import (
	"math"
	"time"
)

// Checkpoints 固定提醒节点（剩余天数）。
var Checkpoints = []int{30, 14, 7, 3, 1, 0}

// ShouldAlert 是否命中告警。
// expireDate/lastAlertDate 为 yyyy-MM-dd 字符串（nil 表示无）。
func ShouldAlert(expireDate, lastAlertDate *string, remindDays int, now time.Time) bool {
	if expireDate == nil || len(*expireDate) < 10 {
		return false
	}
	today := FormatDay(now)
	if lastAlertDate != nil && *lastAlertDate == today {
		return false
	}
	left := DaysLeft(*expireDate, now)
	if left > int64(remindDays) {
		return false
	}
	if left < 0 {
		return true // 已过期，每天提醒
	}
	for _, cp := range Checkpoints {
		if int(left) == cp {
			return true
		}
	}
	return false
}

// DaysLeft 剩余天数（负数已过期）。解析失败返回极大值（视为不告警）。
func DaysLeft(expireDate string, now time.Time) int64 {
	if len(expireDate) < 10 {
		return math.MaxInt64
	}
	expire, err := time.ParseInLocation("2006-01-02", expireDate[:10], time.Local)
	if err != nil {
		return math.MaxInt64
	}
	return int64(expire.Sub(parseDay(now)).Hours() / 24)
}

// FormatDay 时间转 yyyy-MM-dd。
func FormatDay(t time.Time) string { return t.Format("2006-01-02") }

// parseDay 截取到天，保证按自然日计算。
func parseDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
