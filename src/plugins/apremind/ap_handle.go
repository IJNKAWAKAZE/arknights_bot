package apremind

import (
	"arknights_bot/plugins/account"
	"arknights_bot/plugins/notice"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/repo"
	"fmt"
	"strconv"
	"strings"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

// ApHandle 理智提醒
func ApHandle(c *tgbotapi.Context) error {
	param := c.Message.CommandArguments()
	// 已经解绑的用户也要能关闭
	if param == "off" {
		return apRemindOff(c)
	}
	if _, _, ok, err := account.Bound(c); err != nil || !ok {
		return err
	}
	switch param {
	case "":
		return notice.Brief(c, "请指定理智提醒参数，使用 /help 查看使用说明。")
	case "on":
		return apRemindOn(c)
	}
	value, ok := strings.CutPrefix(param, "thr ")
	if !ok {
		return notice.Brief(c, "未知的理智提醒参数，请使用 /help 查看使用说明。")
	}
	threshold, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || threshold < 1 || threshold > 100 {
		return notice.Brief(c, "理智提醒阈值请输入1-100之间的整数！")
	}
	return apSetThreshold(c, threshold)
}

// apRemindOn 开启理智提醒
func apRemindOn(c *tgbotapi.Context) error {
	setting, enabled, err := repo.GetApRemind(c.UserID())
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if enabled {
		threshold := setting.ApThreshold
		if threshold == 0 {
			threshold = defaultApThreshold
		}
		return notice.Brief(c, fmt.Sprintf("已开启理智提醒！当前阈值 %d%%。", threshold))
	}
	if err := repo.Check(repo.EnableApRemind(c.Message.From, defaultApThreshold), c.ChatID()); err != nil {
		return err
	}
	ScheduleNextApCheck(c.UserID())
	return notice.Brief(c, fmt.Sprintf("理智提醒已开启！当理智恢复到 %d%% 时将发送通知。", defaultApThreshold))
}

// apRemindOff 关闭理智提醒
func apRemindOff(c *tgbotapi.Context) error {
	if err := repo.Check(repo.DisableApRemind(c.UserID()), c.ChatID()); err != nil {
		return err
	}
	CancelApCheck(c.UserID())
	cache.RedisDel(notifiedKey(c.UserID()))
	return notice.Brief(c, "理智提醒已关闭！")
}

// apSetThreshold 设置理智提醒阈值
func apSetThreshold(c *tgbotapi.Context, threshold int) error {
	_, enabled, err := repo.GetApRemind(c.UserID())
	if err := repo.Check(err, c.ChatID()); err != nil {
		return err
	}
	if !enabled {
		return notice.Brief(c, "请先开启理智提醒！(/ap on)")
	}
	if err := repo.Check(repo.SetApThreshold(c.UserID(), threshold), c.ChatID()); err != nil {
		return err
	}
	// 阈值变了，之前的提醒作废，立即按新阈值检查
	cache.RedisDel(notifiedKey(c.UserID()))
	ScheduleNextApCheck(c.UserID())
	return notice.Brief(c, fmt.Sprintf("理智提醒阈值已设置为 %d%%", threshold))
}
