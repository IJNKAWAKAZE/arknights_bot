package arknightsnews

import (
	"arknights_bot/config"
	"arknights_bot/utils/cache"
	"arknights_bot/utils/media"
	"arknights_bot/utils/repo"
	"errors"
	"log"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
)

const (
	// pushedKey 保存已经处理完的动态链接
	pushedKey = "tg_arknights"
	// maxAge 之前的动态不再推送，避免首次运行或长时间停机后刷屏
	maxAge = 24 * time.Hour
	// maxAttempts 次（每 30 秒一次）之后不再重试
	maxAttempts = 10
	// albumSize 是 Telegram 一个相册最多能放的数量
	albumSize = 10
)

// getImage 下载图片，测试时替换
var getImage = media.GetImg

// lastError 用来避免每 30 秒重复记录同样的错误
var lastError string

// BilibiliNews 推送新动态。发送成功后才记为已推送，失败的下一轮重试，已经收到的群不会重复收到。
func BilibiliNews() {
	list, err := fetchDynamics()
	if err != nil {
		if err.Error() != lastError {
			log.Println("获取B站动态失败:", err)
		}
		lastError = err.Error()
		return
	}
	lastError = ""
	// 从旧到新推送
	for i := len(list) - 1; i >= 0; i-- {
		d := list[i]
		if cache.RedisSetIsExists(pushedKey, d.link()) {
			continue
		}
		// 没有发布时间时只推送最新一条
		if d.Time.IsZero() && i != 0 || !d.Time.IsZero() && time.Since(d.Time) > maxAge {
			continue
		}
		push(d)
	}
}

// push 把一条动态发到所有开启推送的群
func push(d Dynamic) {
	sentKey, attemptKey := "newsSent:"+d.ID, "newsAttempt:"+d.ID
	finish := func() {
		cache.RedisAddSet(pushedKey, d.link())
		cache.RedisDel(sentKey)
		cache.RedisDel(attemptKey)
	}
	if strings.TrimSpace(d.Text) == "" && len(d.Pics) == 0 || strings.Contains(d.Text, "详情请点击抽奖查看") {
		finish()
		return
	}
	groups, err := repo.GetNewsGroups()
	if err != nil {
		log.Println("查询推送群失败:", err)
		return
	}
	if len(groups) == 0 {
		finish()
		return
	}
	attempt, _ := strconv.Atoi(cache.RedisGet(attemptKey))
	attempt++
	cache.RedisSet(attemptKey, attempt, maxAge)

	files, missing := download(d.Pics)
	if missing > 0 {
		log.Printf("动态 %s 有 %d 张图片下载失败（第 %d 次）", d.ID, missing, attempt)
		if attempt < maxAttempts {
			return
		}
		// 一直下载不到就不再等，用已有的内容发送
	}
	pending := 0
	for _, group := range groups {
		id := strconv.FormatInt(group, 10)
		if cache.RedisSetIsExists(sentKey, id) {
			continue
		}
		if err := send(group, d, files); err != nil {
			log.Printf("推送动态 %s 到群 %d 失败（第 %d 次）：%v", d.ID, group, attempt, err)
			if !isRejected(err) {
				pending++
				continue
			}
		}
		cache.RedisAddSet(sentKey, id)
	}
	if pending == 0 || attempt >= maxAttempts {
		finish()
	}
}

// file 是下载好的图片
type file struct {
	name  string
	data  []byte
	video bool // GIF 转换后的视频
	tall  bool // 长图，作为图片发送会被压缩得看不清
}

func download(pics []Pic) (files []file, missing int) {
	for _, pic := range pics {
		f := file{name: path.Base(pic.Url), tall: pic.Height > pic.Width*3}
		if strings.HasSuffix(pic.Url, ".gif") {
			f.name, f.video = strings.TrimSuffix(f.name, ".gif")+".mp4", true
			f.data = convert2Video(pic.Url)
		} else {
			f.data = getImage(pic.Url)
		}
		if len(f.data) == 0 {
			missing++
			continue
		}
		files = append(files, f)
	}
	return files, missing
}

// send 发送一条动态。Telegram 不接受图片时（过大、尺寸不符等）改为文件，仍不接受就只发文字。
func send(group int64, d Dynamic, files []file) error {
	if len(files) > 0 {
		asDocument := slices.ContainsFunc(files, func(f file) bool { return f.tall })
		err := sendFiles(group, d.Text, files, asDocument)
		if err != nil && isBadRequest(err) && !asDocument {
			log.Printf("动态 %s 作为图片发送失败，改为文件：%v", d.ID, err)
			err = sendFiles(group, d.Text, files, true)
		}
		if err == nil || !isBadRequest(err) {
			return err
		}
		log.Printf("动态 %s 的图片无法发送，只发文字：%v", d.ID, err)
	}
	_, err := config.Arknights.SendText(group, clip(d.Text, 3900)+"\n\n"+d.link())
	return err
}

func sendFiles(group int64, text string, files []file, asDocument bool) error {
	caption := clip(text, 1000)
	if len(files) == 1 {
		f := files[0]
		data := tgbotapi.FileBytes{Name: f.name, Bytes: f.data}
		var msg tgbotapi.Chattable
		switch {
		case asDocument:
			c := tgbotapi.NewDocument(group, data)
			c.Caption = caption
			msg = c
		case f.video:
			c := tgbotapi.NewVideo(group, data)
			c.Caption = caption
			msg = c
		default:
			c := tgbotapi.NewPhoto(group, data)
			c.Caption = caption
			msg = c
		}
		_, err := config.Arknights.Send(msg)
		return err
	}
	// 图片相册的文字放在第一张，文件相册的文字放在最后一个
	captionAt := 0
	if asDocument {
		captionAt = len(files) - 1
	}
	sent := 0
	for _, size := range albums(len(files)) {
		var items []interface{}
		for i := sent; i < sent+size; i++ {
			text := ""
			if i == captionAt {
				text = caption
			}
			items = append(items, inputMedia(files[i], text, asDocument))
		}
		_, err := config.Arknights.SendMediaGroup(tgbotapi.MediaGroupConfig{ChatID: group, Media: items})
		if err != nil {
			if sent == 0 {
				return err
			}
			// 前面的已经发出，重试会让群里重复收到，所以不再重试
			log.Printf("动态的后续图片发送失败（群 %d）：%v", group, err)
			return nil
		}
		sent += size
	}
	return nil
}

func inputMedia(f file, caption string, asDocument bool) interface{} {
	data := tgbotapi.FileBytes{Name: f.name, Bytes: f.data}
	switch {
	case asDocument:
		m := tgbotapi.NewInputMediaDocument(data)
		m.Caption = caption
		return m
	case f.video:
		m := tgbotapi.NewInputMediaVideo(data)
		m.Caption = caption
		return m
	default:
		m := tgbotapi.NewInputMediaPhoto(data)
		m.Caption = caption
		return m
	}
}

// albums 把 n（至少为 2）个文件分成每组 2 到 10 个
func albums(n int) []int {
	var sizes []int
	for n > 0 {
		size := min(n, albumSize)
		if n-size == 1 {
			size-- // 相册至少要有两个，不能剩下单独一个
		}
		sizes = append(sizes, size)
		n -= size
	}
	return sizes
}

// clip 截断文字。Telegram 按 UTF-16 计算长度，表情占两个单位。
func clip(text string, limit int) string {
	length := 0
	for i, r := range text {
		length++
		if r > 0xFFFF {
			length++
		}
		if length > limit {
			return text[:i] + "......"
		}
	}
	return text
}

func isBadRequest(err error) bool {
	var apiErr *tgbotapi.Error
	return errors.As(err, &apiErr) && apiErr.Code == 400
}

// isRejected 判断是否为重试也没有用的错误，例如机器人已不在群里
func isRejected(err error) bool {
	var apiErr *tgbotapi.Error
	return errors.As(err, &apiErr) && (apiErr.Code == 400 || apiErr.Code == 403)
}
