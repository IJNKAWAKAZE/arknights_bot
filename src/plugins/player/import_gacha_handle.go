package player

import (
	"arknights_bot/config"
	"arknights_bot/utils/model"
	"arknights_bot/utils/repo"
	"encoding/json"
	"errors"
	"fmt"

	tgbotapi "github.com/ijnkawakaze/telegram-bot-api"
	"github.com/tidwall/sjson"
	"io"
	"strconv"
	"strings"
)

// ImportGachaHandle 导入抽卡记录：选择角色后等待用户发送文件
var ImportGachaHandle = command{
	prompt: "请选择要导入的角色",
	run:    askGachaFile,
}.handle

// ImportGachaWait 是等待用户发送文件的状态名，注册处理器时使用同一个名字
const ImportGachaWait = "importGacha"

type ImportGachaData struct {
	Data map[string]struct {
		P   string          `json:"p"`
		Pi  string          `json:"pi"`
		C   [][]interface{} `json:"c"`
		Cn  string          `json:"cn"`
		Ci  string          `json:"ci"`
		Pos int             `json:"pos"`
	} `json:"data"`
}

func askGachaFile(q *query) error {
	// 必须先登记等待状态再发送提示，否则用户立刻回复时可能还没登记
	if err := q.Wait(ImportGachaWait, q.UID); err != nil {
		return err
	}
	_, err := q.Send("请将[网站](https://arkgacha.kwer.top/)导出的json文件发送给机器人或使用 /cancel 指令取消操作。", tgbotapi.WithMarkdownV2())
	return err
}

// ImportGachaFile 处理用户发来的抽卡记录文件
func ImportGachaFile(c *tgbotapi.Context) error {
	uid, ok := c.WaitData().(string)
	if !ok {
		return errors.New("导入抽卡记录：缺少角色信息")
	}
	doc := c.Message.Document
	if doc == nil || !strings.HasSuffix(doc.FileName, ".json") {
		// 等待状态在收到消息时已被取走，重新登记让用户可以再发一次
		if err := c.Wait(ImportGachaWait, uid); err != nil {
			return err
		}
		_, err := c.Reply("导入文件格式错误！请重新发送，或使用 /cancel 指令取消操作")
		return err
	}
	f, _, err := config.Arknights.DownloadFile(doc.FileID)
	if err != nil {
		_, _ = c.Send("下载文件失败！")
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		_, _ = c.Send("下载文件失败！")
		return err
	}
	data, err := parseGachaFile(raw)
	if err != nil {
		_, _ = c.Send("解析抽卡记录失败！")
		return err
	}
	if err := addGacha(data, c.UserID(), uid, c.Message.From.FullName()); err != nil {
		_, _ = c.Send("抽卡记录导入失败，请稍后重试。")
		return err
	}
	_, err = c.Send("抽卡记录导入成功！")
	return err
}

func parseGachaFile(raw []byte) (ImportGachaData, error) {
	var data ImportGachaData
	j, err := sjson.SetRaw("{}", "data", string(raw))
	if err != nil {
		return data, err
	}
	err = json.Unmarshal([]byte(j), &data)
	return data, err
}

// addGacha 导入记录，跳过已有相同时间的抽卡
func addGacha(data ImportGachaData, userNumber int64, uid, name string) error {
	existing, err := repo.GetGachaTimes(userNumber, uid)
	if err != nil {
		return err
	}
	records, err := gachaRecords(data, userNumber, uid, name, existing)
	if err != nil {
		return err
	}
	return repo.AddGacha(records)
}

// gachaRecords 把导入文件转换成抽卡记录
func gachaRecords(data ImportGachaData, userNumber int64, uid, name string, existing map[int64]bool) ([]model.UserGacha, error) {
	var records []model.UserGacha
	for k, d := range data.Data {
		seconds, err := strconv.ParseFloat(k, 64)
		if err != nil {
			return nil, fmt.Errorf("抽卡时间格式错误: %w", err)
		}
		ts := int64(seconds * 1000)
		if existing[ts] {
			continue
		}
		for _, c := range d.C {
			if len(c) < 3 {
				return nil, fmt.Errorf("抽卡记录字段不完整")
			}
			charName, nameOK := c[0].(string)
			rarity, rarityOK := c[1].(float64)
			flag, flagOK := c[2].(float64)
			if !nameOK || !rarityOK || !flagOK {
				return nil, fmt.Errorf("抽卡记录字段类型错误")
			}
			records = append(records, model.UserGacha{UserName: name, UserNumber: userNumber, Uid: uid, PoolName: d.P, PoolOrder: int(flag), CharName: charName, IsNew: flag == 1, Rarity: int64(rarity), Ts: ts})
		}
	}
	return records, nil
}
