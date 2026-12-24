package datasource

import (
	"crypto/md5"
	"encoding/hex"
	"net/url"
	"path"
	"strings"
	"testing"
)

func TestWikiImage(t *testing.T) {
	sum := md5.Sum([]byte("头像_阿米娅.png"))
	m := hex.EncodeToString(sum[:])
	want := "https://media.prts.wiki/" + m[:1] + "/" + m[:2] + "/"
	got := wikiImage("头像_阿米娅.png")
	if !strings.HasPrefix(got, want) || !strings.HasSuffix(got, "?image_process=format,webp/quality,Q_90") {
		t.Errorf("wikiImage = %s", got)
	}
}

// 各类干员的立绘文件，顺序是：各阶段立绘在前，皮肤在后（新皮肤排前面、编号大）
func TestPaintings(t *testing.T) {
	cases := []struct {
		name   string
		rarity int
		skins  []string
		want   string
	}{
		{"能天使", 5, []string{"新皮肤", "旧皮肤"}, "立绘_能天使_1.png 立绘_能天使_2.png 立绘_能天使_skin2.png(新皮肤) 立绘_能天使_skin1.png(旧皮肤)"},
		{"芬", 2, []string{"皮肤"}, "立绘_芬_1.png 立绘_芬_skin1.png(皮肤)"},
		{"阿米娅", 4, nil, "立绘_阿米娅_1.png 立绘_阿米娅_2.png 立绘_阿米娅_1+.png"},
		{"阿米娅(近卫)", 4, []string{"皮肤"}, "立绘_阿米娅(近卫)_2.png 立绘_阿米娅(近卫)_skin1.png(皮肤)"},
		{"阿米娅(医疗)", 4, nil, "立绘_阿米娅(医疗)_2.png"},
	}
	for _, c := range cases {
		var got []string
		for _, skin := range paintings(c.name, c.rarity, c.skins) {
			u, err := url.Parse(skin.Url)
			if err != nil {
				t.Fatal(err)
			}
			file := path.Base(u.Path)
			if skin.Name != "" {
				file += "(" + skin.Name + ")"
			}
			got = append(got, file)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s:\n得到 %s\n应为 %s", c.name, strings.Join(got, " "), c.want)
		}
	}
}
