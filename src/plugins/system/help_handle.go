package system

import (
	"arknights_bot/utils/render"
	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"log"
	"sync"
)

// fileId 缓存帮助图片。命令是并发执行的，读写要加锁。
var (
	fileId   string
	fileIdMu sync.Mutex
)

// renderFailed 出图失败时的提示，具体原因只写日志
const renderFailed = "图片生成失败，请稍后重试。"

// HelpHandle 帮助：帮助图片只生成一次，之后用 file_id 发送
func HelpHandle(c *tgbotapi.Context) error {
	stop := c.UploadingPhoto()
	defer stop()

	fileIdMu.Lock()
	cached := fileId
	fileIdMu.Unlock()
	if cached != "" {
		_, err := c.ReplyPhoto(tgbotapi.FileID(cached))
		return err
	}

	pic, err := render.Image("Help.tmpl", helpPage(), render.Options{Scale: 1.5})
	if err != nil {
		log.Println("生成帮助图片失败:", err)
		_, err := c.Reply(renderFailed)
		return err
	}
	msg, err := c.ReplyPhoto(tgbotapi.FileBytes{Bytes: pic})
	if err != nil {
		return err
	}
	fileIdMu.Lock()
	fileId = msg.Photo[0].FileID
	fileIdMu.Unlock()
	return nil
}
