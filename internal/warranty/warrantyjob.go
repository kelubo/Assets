// Package warranty 硬件维保（保外）到期每日邮件告警。
//
// 规则（internal/expiry）：剩余 ≤ remind_days 且命中 30/14/7/3/1/0 天节点
// （保外后每天）发邮件，last_alert_date 当日去重，发送成功才回写，失败次日自动重试。
package warranty

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"assets/internal/expiry"
	"assets/internal/mail"
	"assets/internal/schedule"
	"assets/internal/store"
)

// Job 维保到期告警任务。
type Job struct {
	store    *store.Store
	sender   *mail.Sender
	checkH   int
	checkM   int
	lastSent map[string]string
}

// New 创建任务。
func New(st *store.Store, sender *mail.Sender, checkHour, checkMinute int) *Job {
	return &Job{store: st, sender: sender, checkH: checkHour, checkM: checkMinute, lastSent: map[string]string{}}
}

// Start 启动每日定时循环（阻塞，调用方起 goroutine）。
func (j *Job) Start() {
	schedule.Daily(j.checkH, j.checkM, func() { j.Run("定时巡检") })
}

// Run 告警主体。
func (j *Job) Run(trigger string) {
	if !j.sender.Enabled() {
		log.Printf("维保告警：邮件未配置，跳过（%s）", trigger)
		return
	}
	list, err := j.store.ListWarranties()
	if err != nil {
		log.Printf("维保告警查询失败：%v", err)
		return
	}
	mailMap := map[string][]store.Warranty{}
	var order []string
	now := time.Now()
	for _, x := range list {
		remind := 30
		if x.RemindDays != nil {
			remind = *x.RemindDays
		}
		if expiry.ShouldAlert(x.WarrantyEnd, x.LastAlertDate, remind, now) {
			emails := strings.TrimSpace(derefStr(x.OwnerEmail, ""))
			if emails != "" {
				if _, seen := mailMap[emails]; !seen {
					order = append(order, emails)
				}
				mailMap[emails] = append(mailMap[emails], x)
			}
		}
	}

	hit := 0
	today := expiry.FormatDay(now)
	for _, emails := range order {
		group := mailMap[emails]
		hit += len(group)
		if j.lastSent[emails] == today {
			continue
		}
		subject := fmt.Sprintf("【保外提醒】硬件维保到期提醒（%d 台）", len(group))
		content := buildAlertHTML(group, trigger)
		if err := j.sender.SendHTML(subject, content, emails); err != nil {
			log.Printf("维保告警邮件发送失败：%s：%v", emails, err)
			continue
		}
		j.lastSent[emails] = today
		for i := range group {
			if err := j.store.SetLastAlertDate(group[i].ID, today); err != nil {
				log.Printf("维保告警回写失败（id=%d）：%v", group[i].ID, err)
			}
		}
		log.Printf("维保告警邮件发送成功：%s（%d 台）", emails, len(group))
	}
	log.Printf("硬件维保到期巡检完成（%s）：命中告警 %d。", trigger, hit)
}

// buildAlertHTML 生成告警邮件 HTML 表格。
func buildAlertHTML(group []store.Warranty, trigger string) string {
	var sb strings.Builder
	sb.WriteString("<p>以下硬件设备已进入维保到期提醒区间，请及时评估续保或换机：</p>")
	sb.WriteString("<table border='1' cellpadding='6' cellspacing='0'>")
	sb.WriteString("<tr><th>设备</th><th>类型</th><th>原厂</th><th>资产编号</th><th>保外日期</th><th>剩余天数</th></tr>")
	now := time.Now()
	for _, x := range group {
		left := "-"
		if x.WarrantyEnd != nil {
			d := expiry.DaysLeft(*x.WarrantyEnd, now)
			if d < 0 {
				left = "已保外 " + strconv.FormatInt(-d, 10) + " 天"
			} else {
				left = strconv.FormatInt(d, 10)
			}
		}
		sb.WriteString("<tr><td>" + x.Name + "</td><td>" + derefStr(x.DeviceType, "") +
			"</td><td>" + derefStr(x.Vendor, "") + "</td><td>" + derefStr(x.AssetCode, "") +
			"</td><td>" + derefStr(x.WarrantyEnd, "-") + "</td><td>" + left + "</td></tr>")
	}
	sb.WriteString("</table>")
	sb.WriteString("<p>巡检时间：" + now.Format("2006-01-02 15:04:05") + "（" + trigger + "）</p>")
	return sb.String()
}

func derefStr(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}
