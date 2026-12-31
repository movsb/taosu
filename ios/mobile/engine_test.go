package mobile

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"taosu/core"
	"taosu/dicts"
)

func typeText(e *Engine, text string) Response {
	var result Response
	for _, c := range text {
		result = e.Request("key", core.Text, string(c))
	}
	return result
}

func TestBundledInput(t *testing.T) {
	dictionary, err := core.LoadBundledDictionary(dicts.Files)
	if err != nil {
		t.Fatal(err)
	}
	e := New(dictionary.Lookup)
	typeText(e, "imde")
	if r := e.Request("commit", 0, ""); r.Commit != "没有" || r.Code != "" {
		t.Fatalf("五笔提交：%+v", r)
	}
	typeText(e, "imde")
	if r := e.Request("literal", 0, "3"); r.Commit != "没有3" || r.Code != "" {
		t.Fatalf("五笔与数字：%+v", r)
	}
	typeText(e, "imde")
	if r := e.Request("literal", 0, "，"); r.Commit != "没有，" {
		t.Fatalf("标点不能翻页：%+v", r)
	}
	typeText(e, "imde")
	if r := e.Request("key", core.Enter, ""); r.Commit != "imde" || r.Code != "" {
		t.Fatalf("有中文候选时回车仍提交编码：%+v", r)
	}
}

func TestTouchActions(t *testing.T) {
	e := New(func(_ core.Mode, code string) []core.Candidate {
		if code != "a" {
			return nil
		}
		return []core.Candidate{{Text: "工"}, {Text: "式"}, {Text: "戒"}, {Text: "芽"}, {Text: "苇"}, {Text: "花"}}
	})
	for _, action := range []string{"previous", "next"} {
		if r := e.Request(action, 0, ""); r.Commit != "" || r.Code != "" {
			t.Fatalf("空闲翻页应无副作用：%+v", r)
		}
	}
	typeText(e, "a")
	if r := e.Request("next", 0, ""); r.Page != 1 || len(r.Rows) != 1 || r.Rows[0].Text != "花" {
		t.Fatalf("下一页：%+v", r)
	}
	if r := e.Request("select", 1, ""); r.Error == "" || r.Code != "a" {
		t.Fatalf("拒绝失效候选：%+v", r)
	}
	if r := e.Request("select", 0, ""); r.Commit != "花" || r.Code != "" {
		t.Fatalf("触摸按当前页选词：%+v", r)
	}
	typeText(e, "a")
	if r := e.Request("literal", 0, "2"); r.Commit != "工2" {
		t.Fatalf("数字不应选择第二候选：%+v", r)
	}
	typeText(e, "a")
	if r := e.Request("key", core.Enter, ""); r.Commit != "a" {
		t.Fatalf("回车提交原码：%+v", r)
	}
	typeText(e, "a")
	e.Request("discard", 0, "")
	if r := e.Request("key", core.Backspace, ""); r.Handled {
		t.Fatalf("空闲退格应交给宿主：%+v", r)
	}

}

func TestEmojiCommit(t *testing.T) {
	e := New(func(_ core.Mode, code string) []core.Candidate {
		if code == "imde" {
			return []core.Candidate{{Text: "没有"}}
		}
		return nil
	})
	typeText(e, "imde")
	r := e.Request("emoji", 0, "👩‍💻")
	if r.Commit != "没有👩‍💻" || r.Code != "" || !r.Handled || r.Error != "" {
		t.Fatalf("待选时输入表情：%+v", r)
	}
	r = e.Request("emoji", 0, "😀")
	if r.Commit != "😀" || r.Code != "" || !r.Handled || r.Error != "" {
		t.Fatalf("输入表情：%+v", r)
	}
	for _, text := range []string{"", string([]byte{0xff})} {
		if r = e.Request("emoji", 0, text); r.Error == "" {
			t.Fatalf("应拒绝无效表情文本 %q：%+v", text, r)
		}
	}
	typeText(e, "zm")
	if r = e.Request("emoji", 0, "😀"); r.Error == "" || !r.Composing {
		t.Fatalf("造词中应拒绝表情：%+v", r)
	}
}

func TestInvalidInputPreservesComposition(t *testing.T) {
	e := New(nil)
	typeText(e, "abc")
	for _, input := range []struct {
		action string
		key    core.Key
		text   string
	}{
		{"key", core.Text, "ab"},
		{"key", core.Text, ""},
		{"key", core.Text, string([]byte{0xff})},
		{"key", 255, ""},
		{"key", core.Space, "a"},
		{"literal", 0, ""},
		{"literal", 0, "ab"},
		{"select", 255, ""},
		{"unknown", 0, ""},
	} {
		r := e.Request(input.action, input.key, input.text)
		if r.Error == "" || r.Code != "abc" || r.Commit != "" {
			t.Fatalf("%+v：%+v", input, r)
		}
	}
}

func TestMissingBundledDictionary(t *testing.T) {
	if _, err := core.LoadBundledDictionary(fstest.MapFS{}); err == nil {
		t.Fatal("缺少词库应返回错误")
	}
}

func TestWubiOnlyAndRawReturn(t *testing.T) {
	e := New(nil)
	typeText(e, "hello")
	for _, key := range []core.Key{core.LeftShift, core.RightShift} {
		r := e.Request("key", key, "")
		if r.Error == "" || r.Code != "hello" || e.engine.Mode() != core.Wubi {
			t.Fatalf("不能切换英文或拼音：%+v", r)
		}
	}
	if r := e.Request("key", core.Enter, ""); r.Commit != "hello" || r.Code != "" {
		t.Fatalf("回车直接提交英文编码：%+v", r)
	}
	if r := e.Request("key", core.Enter, ""); r.Handled || r.Commit != "" {
		t.Fatalf("空闲回车应交给宿主换行：%+v", r)
	}
	if r := e.Request("key", core.Text, ";"); r.Commit != "；" || e.engine.Mode() != core.Wubi {
		t.Fatalf("分号不能进入临时拼音：%+v", r)
	}
}

func TestToneLiteralInput(t *testing.T) {
	e := New(func(_ core.Mode, code string) []core.Candidate {
		if code == "imde" {
			return []core.Candidate{{Text: "没有"}}
		}
		return nil
	})
	typeText(e, "imde")
	if r := e.Request("literal", 0, "ā"); r.Commit != "没有ā" || r.Code != "" {
		t.Fatalf("待选时输入声调应先提交候选：%+v", r)
	}
	for _, tone := range []string{"ā", "á", "ǎ", "à", "ē", "é", "ě", "è", "ī", "í", "ǐ", "ì", "ō", "ó", "ǒ", "ò", "ū", "ú", "ǔ", "ù", "ǖ", "ǘ", "ǚ", "ǜ", "ü"} {
		if r := e.Request("literal", 0, tone); r.Commit != tone || r.Error != "" || r.Code != "" {
			t.Fatalf("声调字符 %s：%+v", tone, r)
		}
	}
	for _, upper := range []string{"A", "H", "I"} {
		if r := e.Request("literal", 0, upper); r.Commit != upper || r.Error != "" || r.Code != "" {
			t.Fatalf("大写字符 %s：%+v", upper, r)
		}
	}
	typeText(e, "imde")
	if r := e.Request("literal", 0, "A"); r.Commit != "没有A" || r.Code != "" {
		t.Fatalf("待选时输入大写应先提交候选：%+v", r)
	}
}

func TestContinuousCandidatesLimitedTo30(t *testing.T) {
	values := make([]core.Candidate, 400)
	for i := range values {
		values[i].Text = strconv.Itoa(i)
	}
	e := New(func(_ core.Mode, code string) []core.Candidate { return values })
	r := typeText(e, "a")
	if len(r.Candidates) != 30 || r.Candidates[29] != "29" || r.Total != 30 || r.Page != 0 {
		t.Fatalf("连续候选列表：%+v", r)
	}
	for _, index := range []string{"-1", "30", "399", "invalid"} {
		r = e.Request("select-candidate", 0, index)
		if r.Error == "" || r.Code != "a" || r.Page != 0 {
			t.Fatalf("无效索引改变输入状态：%+v", r)
		}
	}
	for i := 0; i < 10; i++ {
		r = e.Request("next", 0, "")
	}
	if r.Page != 5 || len(r.Rows) != 5 || r.Total != 30 {
		t.Fatalf("不能访问截断后的候选页：%+v", r)
	}
	r = e.Request("select-candidate", 0, "29")
	if r.Commit != "29" || r.Code != "" || len(r.Candidates) != 0 {
		t.Fatalf("点击原分页之外的候选：%+v", r)
	}
}

func TestUnicodeMode(t *testing.T) {
	e := New(func(_ core.Mode, code string) []core.Candidate {
		if code == "imde" {
			return []core.Candidate{{Text: "没有"}}
		}
		return nil
	})
	typeText(e, "imde")
	r := e.Request("unicode", 0, "")
	if !r.Unicode || r.Commit != "没有" || r.Query != "" || r.Code != "" || !r.Handled {
		t.Fatalf("进入 Unicode 搜索前先提交候选：%+v", r)
	}
	typeText(e, "Command")
	r = e.Request("view", 0, "")
	if !r.Unicode || r.Query != "Command" || r.Total != 0 || len(r.Candidates) != 0 {
		t.Fatalf("查询输入：%+v", r)
	}
	r = e.Request("key", core.Backspace, "")
	if r.Query != "Comman" {
		t.Fatalf("退格：%+v", r)
	}
	r = e.Request("key", core.Space, "")
	if r.Query != "Comman " {
		t.Fatalf("空格：%+v", r)
	}
	r = e.Request("literal", 0, "⌘")
	if r.Error == "" || r.Query != "Comman " {
		t.Fatalf("拒绝非 ASCII 查询字符：%+v", r)
	}
	e.Request("discard", 0, "")
	e.Request("unicode", 0, "")
	typeText(e, "1F600")
	if r = e.Request("view", 0, ""); r.Query != "1F600" {
		t.Fatalf("码位查询：%+v", r)
	}
	r = e.Request("unicode-commit", 0, "😀")
	if r.Unicode || r.Query != "" || r.Commit != "😀" || !r.Handled {
		t.Fatalf("提交结果退出搜索：%+v", r)
	}
	e.Request("unicode", 0, "")
	typeText(e, "ab")
	r = e.Request("key", core.Backspace, "")
	if !r.Unicode || r.Query != "a" {
		t.Fatalf("删除查询字符：%+v", r)
	}
	r = e.Request("key", core.Backspace, "")
	if !r.Unicode || r.Query != "" {
		t.Fatalf("空查询仍保留搜索：%+v", r)
	}
	r = e.Request("key", core.Backspace, "")
	if r.Unicode || r.Query != "" || !r.Handled {
		t.Fatalf("空查询退格退出搜索：%+v", r)
	}
	e.Request("unicode", 0, "")
	typeText(e, "x")
	r = e.Request("discard", 0, "")
	if r.Unicode || r.Query != "" {
		t.Fatalf("取消搜索：%+v", r)
	}
	typeText(e, "zm")
	r = e.Request("unicode", 0, "")
	if r.Error == "" || !r.Composing || r.Unicode {
		t.Fatalf("造词中不进入字符搜索：%+v", r)
	}
}

func TestUnicodeSearch(t *testing.T) {
	for query, want := range map[string]string{
		"command":            "⌘",
		"u?command":          "⌘",
		"1F600":              "😀",
		"U+1F600":            "😀",
		"u+1F600":            "😀",
		"+1F600":             "😀",
		"woman technologist": "👩‍💻",
	} {
		results, err := SearchUnicode(query)
		if err != nil || len(results) == 0 || results[0].Text != want {
			t.Fatalf("SearchUnicode(%q) = %+v, %v", query, results, err)
		}
	}
	for _, query := range []string{"", "U+", "U+110000", "U+D800"} {
		results, err := SearchUnicode(query)
		if err != nil || len(results) != 0 {
			t.Fatalf("无效码位查询 %q 应无结果：%+v, %v", query, results, err)
		}
	}
	results, err := SearchUnicode("face")
	if err != nil || len(results) == 0 || len(results) > candidateLimit {
		t.Fatalf("搜索数量和限制：%d, %v", len(results), err)
	}
	hasName := false
	for _, result := range results {
		if result.Text == "😀" || strings.Contains(strings.ToLower(result.Name), "face") {
			hasName = true
		}
	}
	if !hasName {
		t.Fatalf("合法码位输入也应继续查询名称：%+v", results)
	}
}

func TestWubiPhrase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/wubi", []byte("你\twqiy\n好\tvbg\n你好\twqvb\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/pinyin", nil, 0600); err != nil {
		t.Fatal(err)
	}
	base, err := core.LoadDictionary(dir+"/wubi", dir+"/pinyin")
	if err != nil {
		t.Fatal(err)
	}
	open := func() *Engine {
		k, err := core.NewKeyboard(base, dir)
		if err != nil {
			t.Fatal(err)
		}
		return NewKeyboard(k)
	}
	e := open()
	if r := typeText(e, "zm"); !r.Composing || r.Code != "" || r.Commit != "" {
		t.Fatal(r)
	}
	for _, key := range []core.Key{core.Space, core.Enter} {
		if r := e.Request("key", key, ""); !r.Handled || !r.Composing || r.Commit != "" {
			t.Fatal(r)
		}
	}
	if r := e.Request("key", core.Backspace, ""); !r.Handled || r.Composing || r.Error != "" {
		t.Fatalf("空白造词退格退出：%+v", r)
	}
	typeText(e, "zm")
	typeText(e, "wqiy")
	if r := e.Request("key", core.Space, ""); r.Phrase != "你" || r.Code != "" {
		t.Fatal(r)
	}
	if r := e.Request("key", core.Backspace, ""); r.Phrase != "" || !r.Composing {
		t.Fatalf("造词逐字退格：%+v", r)
	}
	if r := e.Request("key", core.Backspace, ""); r.Composing || r.Error != "" {
		t.Fatalf("空草稿退格退出：%+v", r)
	}
	typeText(e, "zm")
	if r := typeText(e, "wqiy"); r.Total != 1 || r.Code != "wqiy" || r.Phrase != "" || r.Commit != "" {
		t.Fatal(r)
	}
	if r := e.Request("key", core.Space, ""); r.Phrase != "你" || r.Code != "" || r.Commit != "" {
		t.Fatal(r)
	}
	typeText(e, "v")
	if r := e.Request("literal", 0, "3"); r.Code != "v" || r.Commit != "" || r.Phrase != "你" {
		t.Fatal(r)
	}
	if r := e.Request("key", core.Enter, ""); r.Code != "v" || r.Saved {
		t.Fatal(r)
	}
	if r := e.Request("select-candidate", 0, "0"); r.Phrase != "你好" || r.PhraseCode != "wqvb" {
		t.Fatal(r)
	}
	if r := e.Request("save", 0, ""); r.Error != "词条已存在" || r.Phrase != "你好" {
		t.Fatal(r)
	}
	typeText(e, "a")
	for _, want := range []string{"你好", "你", ""} {
		if r := e.Request("key", core.Backspace, ""); r.Phrase != want || r.Code != "" {
			t.Fatal(r)
		}
	}
	typeText(e, "v")
	e.Request("key", core.Space, "")
	if r := typeText(e, "wqvb"); r.Total != 1 || r.Code != "wqvb" || r.Phrase != "好" {
		t.Fatal(r)
	}
	if r := e.Request("select-candidate", 0, "0"); r.Phrase != "好你好" || r.PhraseCode != "vwvb" {
		t.Fatal(r)
	}
	if r := e.Request("key", core.Enter, ""); !r.Saved || r.Composing || r.Commit != "" || !r.Handled {
		t.Fatal(r)
	}
	for _, session := range []*Engine{e, open()} {
		if r := typeText(session, "vwvb"); r.Total != 1 || r.Candidates[0] != "好你好" || r.Commit != "" {
			t.Fatal(r)
		}
		session.Request("discard", 0, "")
	}
	typeText(e, "zmvwvb")
	e.Request("key", core.Space, "")
	if r := e.Request("save", 0, ""); r.Error != "词条已存在" || !r.Composing {
		t.Fatal(r)
	}
	if r := e.Request("discard", 0, ""); r.Composing || r.Phrase != "" || r.Commit != "" {
		t.Fatal(r)
	}
	typeText(e, "vb")
	if !e.keyboard.CanCollect("好你", "vb") || e.keyboard.CanCollect("好你好", "vb") || e.keyboard.CanCollect("你好", "wq") {
		t.Fatal("外部候选应过滤内置和已收录词")
	}
	if r := e.Request("external", 0, "你你"); r.Error == "" || r.Code != "vb" || r.Commit != "" {
		t.Fatal(r)
	}
	if r := e.Request("external", 0, "好你"); r.Commit != "好你" || r.Code != "" || !r.Handled {
		t.Fatal(r)
	}
	if r := typeText(open(), "vbwq"); r.Total != 1 || r.Candidates[0] != "好你" {
		t.Fatal(r)
	}
	u, err := core.LoadUser(dir)
	if err != nil || len(u.Counts) != 2 || u.Counts["好你"] != 1 || u.Counts["好你好"] != 1 {
		t.Fatal(u, err)
	}
}

func TestTemporaryPinyin(t *testing.T) {
	dictionary, err := core.LoadBundledDictionary(dicts.Files)
	if err != nil {
		t.Fatal(err)
	}
	e := NewDictionary(dictionary)
	if r := typeText(e, "zp"); !r.Pinyin || r.Query != "" || r.Code != "" || r.Commit != "" {
		t.Fatalf("进入临时拼音：%+v", r)
	}
	for _, key := range []core.Key{core.Space, core.Enter} {
		if r := e.Request("key", key, ""); !r.Pinyin || !r.Handled || r.Commit != "" {
			t.Fatalf("空拼音不能上屏：%+v", r)
		}
	}
	r := typeText(e, "shi")
	if r.Total <= candidateLimit || len(r.Candidates) != r.Total || len(r.Details) != r.Total || r.Code != "" || r.Query != "shi" {
		t.Fatalf("保留全部候选及编码：%+v", r)
	}
	seen := make(map[string]bool)
	for i, word := range r.Candidates {
		if seen[word] || len([]rune(word)) != 1 {
			t.Fatalf("仅包含不重复单字：%s", word)
		}
		seen[word] = true
		if word == "是" && r.Details[i] != "jghu" {
			t.Fatalf("显示五笔全码：%s", r.Details[i])
		}
	}
	if !seen["是"] {
		t.Fatal("缺少常用同音字")
	}
	last, index := r.Candidates[r.Total-1], r.Total-1
	if invalid := e.Request("select-candidate", 0, strconv.Itoa(r.Total)); invalid.Error == "" || !invalid.Pinyin || invalid.Commit != "" {
		t.Fatalf("拒绝失效候选：%+v", invalid)
	}
	if r := e.Request("select-candidate", 0, strconv.Itoa(index)); r.Commit != last || r.Pinyin || r.Query != "" || r.Code != "" || r.Total != 0 {
		t.Fatalf("末尾候选上屏后退出：%+v", r)
	}
	if r := typeText(e, "imde"); r.Total == 0 || r.Candidates[0] != "没有" {
		t.Fatalf("恢复五笔：%+v", r)
	}
	e.Request("discard", 0, "")
	for _, reading := range []string{"zhong", "chong"} {
		r := typeText(e, "zp"+reading)
		found := false
		for _, word := range r.Candidates {
			found = found || word == "重"
		}
		if !found {
			t.Fatalf("多音字 %s 未找到重", reading)
		}
		e.Request("discard", 0, "")
	}
	if r := typeText(e, "zplv"); r.Total == 0 {
		t.Fatalf("v 输入 ü：%+v", r)
	}
	if r := e.Request("key", core.Enter, ""); r.Commit == "" || r.Pinyin {
		t.Fatalf("回车确认候选：%+v", r)
	}
	typeText(e, "zpni")
	if r := e.Request("literal", 0, "1"); r.Error == "" || r.Commit != "" || r.Query != "ni" {
		t.Fatalf("不混入符号或外部候选：%+v", r)
	}
	for _, query := range []string{"n", "", ""} {
		r := e.Request("key", core.Backspace, "")
		if r.Query != query || !r.Handled || r.Commit != "" || (query == "n" && !r.Pinyin) {
			t.Fatalf("退格编辑或退出：%+v", r)
		}
	}
	if e.Request("view", 0, "").Pinyin {
		t.Fatal("空输入退格应退出")
	}
	typeText(e, "zpzzzzzz")
	if r := e.Request("key", core.Space, ""); !r.Pinyin || r.Commit != "" {
		t.Fatalf("无候选不提交原拼音：%+v", r)
	}
	if r := e.Request("key", core.Escape, ""); r.Pinyin || r.Query != "" {
		t.Fatalf("取消临时拼音：%+v", r)
	}
}
