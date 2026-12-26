package library

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"reflect"
	"strings"
	"testing"

	"yechuan/internal/core"
)

func TestVersionAssetLinks(t *testing.T) {
	book, first, second, hidden := core.ID(), core.ID(), core.ID(), core.ID()
	path := "/api/books/" + book + "/assets/"
	private := "![草稿](" + path + hidden + ")"
	body := strings.Join([]string{
		"![图](" + path + first + " \"图片\")",
		"[文件][ref]",
		"[重复](" + path + first + ")",
		path + hidden,
		"`" + private + "`",
		"~~~md\n" + private + "\n~~~",
		"", "    " + private,
		"", "[ref]: " + path + second,
		"[unused]: " + path + hidden,
	}, "\n")
	ids, err := assetIDs(body, book)
	if err != nil || !reflect.DeepEqual(ids, []string{first, second}) {
		t.Fatalf("引用错误 %v %v", ids, err)
	}
	for _, link := range []string{
		"/api/books/" + core.ID() + "/assets/" + first, path + "broken",
	} {
		if _, err = assetIDs("[越界]("+link+")", book); err == nil {
			t.Fatal("不应接受无效或外文集引用")
		}
	}
}

func TestUploadContent(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 5))); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	file, err := decodeUpload(" 图.png ", encoded)
	if err != nil || file.MediaType != "image/png" || file.Name != "图.png" || !bytes.Equal(file.Data, buf.Bytes()) {
		t.Fatal("未保留图片")
	}
	html := base64.StdEncoding.EncodeToString([]byte("<script>alert(1)</script>"))
	fake, err := decodeUpload("图.png", html)
	if err != nil || fake.MediaType != attachment {
		t.Fatal("不能按后缀判断图片")
	}
	for _, name := range []string{"../a", "a\\b", ".", "..", "\u202eexe", "abc\r\nxyz", strings.Repeat("文", 86)} {
		if _, err := decodeUpload(name, encoded); err == nil {
			t.Errorf("接受了无效文件名 %q", name)
		}
	}
	for _, data := range []string{"", "bad!", "data:image/png;base64," + encoded, base64.StdEncoding.EncodeToString(make([]byte, maxAssetSize+1))} {
		if _, err := decodeUpload("a", data); err == nil {
			t.Error("错误接受不可用或超限文件")
		}
	}
}
