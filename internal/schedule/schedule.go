// Package schedule 每日定时触发器。
//
// 各告警类任务（SSL 证书、域名等到期提醒）共用：到达指定本地时间每天执行一次。
package schedule

import "time"

// Daily 每天 hour:minute（本地时间）执行一次 fn，阻塞运行。
func Daily(hour, minute int, fn func()) {
	for {
		now := time.Now()
		next := NextRun(now, hour, minute)
		time.Sleep(time.Until(next))
		fn()
	}
}

// NextRun 计算下一次执行的绝对时间。
func NextRun(now time.Time, hour, minute int) time.Time {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next
}
