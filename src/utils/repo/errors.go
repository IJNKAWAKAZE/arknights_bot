package repo

import (
	"arknights_bot/config"
	"fmt"
	"gorm.io/gorm"
	"log"
)

// Check 在数据库操作失败时提示用户，并返回带说明的错误。
// 发生错误时，调用方必须立即返回，避免提示成功或修改内存状态。
func Check(err error, chatID int64) error {
	if err == nil {
		return nil
	}
	if _, sendErr := config.Arknights.SendText(chatID, "数据库操作失败，请稍后重试。"); sendErr != nil {
		log.Println("发送数据库错误提示失败:", sendErr)
	}
	return fmt.Errorf("数据库操作失败: %w", err)
}

// CheckDB 同 Check，接受 gorm 的执行结果
func CheckDB(result *gorm.DB, chatID int64) error { return Check(result.Error, chatID) }
