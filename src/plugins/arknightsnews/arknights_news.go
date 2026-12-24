package arknightsnews

import (
	"arknights_bot/config"
	"arknights_bot/utils/httpx"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/tidwall/gjson"
	ffmpeg "github.com/u2takey/ffmpeg-go"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type Payload struct {
	Payload string `json:"payload"`
}

type Pic struct {
	Url    string `json:"url"`
	Height int64  `json:"height"`
	Width  int64  `json:"width"`
}

// convert2Video 把 GIF 转成视频
func convert2Video(url string) []byte {
	res, err := httpx.Open(url)
	if err != nil {
		log.Println("下载动态视频失败:", err)
		return nil
	}
	defer res.Body.Close()
	input, err := os.CreateTemp("", "arkbot-*.gif")
	if err != nil {
		log.Println(err)
		return nil
	}
	defer os.Remove(input.Name())
	_, copyErr := io.Copy(input, res.Body)
	closeErr := input.Close()
	if copyErr != nil || closeErr != nil {
		log.Println("保存动态视频失败:", copyErr, closeErr)
		return nil
	}
	output, err := os.CreateTemp("", "arkbot-*.mp4")
	if err != nil {
		log.Println(err)
		return nil
	}
	output.Close()
	defer os.Remove(output.Name())
	if err := ffmpeg.Input(input.Name()).Output(output.Name(), ffmpeg.KwArgs{"c:v": "libx264", "pix_fmt": "yuv420p", "vf": "scale=trunc(iw/2)*2:trunc(ih/2)*2"}).OverWriteOutput().Run(); err != nil {
		log.Println("转换动态视频失败:", err)
		return nil
	}
	data, err := os.ReadFile(output.Name())
	if err != nil {
		log.Println(err)
		return nil
	}
	return data
}

// Dynamic 是一条B站动态
type Dynamic struct {
	ID   string
	Time time.Time
	Text string
	Pics []Pic
}

func (d Dynamic) link() string { return "https://t.bilibili.com/" + d.ID }

// buvidTTL 是一对 buvid 的使用时间，到期后重新申请
const buvidTTL = 6 * time.Hour

// B站的接口要带上 buvid 这对 cookie 才能访问。申请一次后留着反复用，不必每次轮询都重新申请。
// 动态轮询同一时间只有一个在跑，所以这里不需要加锁。
var (
	buvidCookie  string
	buvidExpires time.Time
)

// getBuvidCookie 返回带 buvid 的 cookie，没有或过期时重新申请
func getBuvidCookie() (string, error) {
	if buvidCookie != "" && time.Now().Before(buvidExpires) {
		return buvidCookie, nil
	}
	b3, b4, err := generateBuvid()
	if err != nil {
		return "", err
	}
	if err := registerBuvid(b3, b4); err != nil {
		return "", err
	}
	cookie := fmt.Sprintf("buvid3=%s; buvid4=%s", b3, b4)
	// 没拿到 buvid 时不保存，下次再申请
	if b3 != "" {
		buvidCookie, buvidExpires = cookie, time.Now().Add(buvidTTL)
	}
	return cookie, nil
}

// fetchDynamics 获取最近的动态，按发布时间从新到旧，不含置顶
func fetchDynamics() ([]Dynamic, error) {
	cookie, err := getBuvidCookie()
	if err != nil {
		return nil, err
	}
	body, err := requestBili("GET", cookie, config.Get().API.BilibiliDynamic, nil)
	if err != nil {
		return nil, err
	}
	result := gjson.ParseBytes(body)
	if code := result.Get("code").Int(); code != 0 {
		// 被接口拒绝时，这对 buvid 可能已经失效，下次换一对新的
		buvidCookie = ""
		return nil, fmt.Errorf("B站接口返回 %d: %s", code, result.Get("message").String())
	}
	return parseDynamics(result), nil
}

func parseDynamics(result gjson.Result) []Dynamic {
	var list []Dynamic
	for _, item := range result.Get("data.items").Array() {
		if item.Get("modules.module_tag.text").String() == "置顶" {
			continue
		}
		d := Dynamic{ID: item.Get("id_str").String()}
		if d.ID == "" {
			continue
		}
		if ts := item.Get("modules.module_author.pub_ts").Int(); ts > 0 {
			d.Time = time.Unix(ts, 0)
		}
		major := item.Get("modules.module_dynamic.major")
		switch item.Get("type").String() {
		case "DYNAMIC_TYPE_DRAW":
			d.Text = major.Get("opus.summary.text").String()
			d.Pics = parsePics(major)
		case "DYNAMIC_TYPE_WORD":
			d.Text = major.Get("opus.summary.text").String()
		case "DYNAMIC_TYPE_AV":
			d.Text = major.Get("archive.title").String() + "\n\n" + major.Get("archive.desc").String() +
				"\n视频链接：https:" + major.Get("archive.jump_url").String()
			d.Pics = []Pic{{Url: major.Get("archive.cover").String()}}
		case "DYNAMIC_TYPE_FORWARD":
			orig := item.Get("orig.modules.module_dynamic.major")
			d.Text = item.Get("modules.module_dynamic.desc.text").String() + "\n\n" + orig.Get("opus.summary.text").String()
			d.Pics = parsePics(orig)
		case "DYNAMIC_TYPE_ARTICLE":
			d.Text = strings.ReplaceAll(major.Get("opus.summary.text").String(), "[图片]", "") +
				"\n\n专栏地址：https:" + major.Get("opus.jump_url").String()
			d.Pics = parsePics(major)
		}
		list = append(list, d)
	}
	return list
}

func parsePics(major gjson.Result) []Pic {
	var pics []Pic
	for _, pic := range major.Get("opus.pics").Array() {
		pics = append(pics, Pic{Url: pic.Get("url").String(), Height: pic.Get("height").Int(), Width: pic.Get("width").Int()})
	}
	return pics
}

func generateBuvid() (string, string, error) {
	url := config.Get().API.BilibiliBuvid
	resBody, err := requestBili("GET", "", url, nil)
	if err != nil {
		return "", "", err
	}
	jsonData := gjson.ParseBytes(resBody)
	b3 := jsonData.Get("data.b_3").String()
	b4 := jsonData.Get("data.b_4").String()
	return b3, b4, nil
}

func registerBuvid(b3, b4 string) error {
	url := config.Get().API.BilibiliRegisterBuvid
	jsonData := `{"3064":2,"5062":"1704899411253","03bf":"","39c8":"333.937.fp.risk","34f1":"","d402":"","654a":"","6e7c":"360x668","3c43":{"2673":0,"5766":24,"6527":0,"7003":1,"807e":1,"b8ce":"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/118.0.0.0 Mobile Safari/537.36 EdgA/118.0.2088.66","641c":0,"07a4":"zh-CN","1c57":4,"0bd0":8,"fc9d":-480,"6aa9":"Asia/Shanghai","75b8":1,"3b21":1,"8a1c":1,"d52f":"not available","adca":"Linux armv81","80c9":[],"13ab":"zMgAAAAASUVORK5CYII=","bfe9":"mgQDEKAKxirCZRFLCvwP8Bjez5pveZop4AAAAASUVORK5CYII=","6bc5":"Google Inc. (ARM)~ANGLE (ARM, Mali-G57 MC2, OpenGL ES 3.2)","ed31":0,"72bd":0,"097b":0,"d02f":"124.08072766105033"},"54ef":"{}","8b94":"","df35":"A95D3545-DEC10-D817-35410-531784C2281905903infoc","07a4":"zh-CN","5f45":null,"db46":0}`
	payload := Payload{
		Payload: jsonData,
	}
	payloadb, _ := json.Marshal(payload)
	_, err := requestBili("POST", fmt.Sprintf("buvid3=%s; buvid4=%s", b3, b4), url, bytes.NewReader(payloadb))
	if err != nil {
		return err
	}
	return nil
}

func requestBili(method, cookie, url string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Add("User-Agent", config.Get().API.UserAgent)
	req.Header.Add("referer", "https://m.bilibili.com/")
	req.Header.Add("Content-Type", "application/json")
	if cookie != "" {
		req.Header.Add("Cookie", cookie)
	}
	res, err := httpx.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(res.Body)
}
