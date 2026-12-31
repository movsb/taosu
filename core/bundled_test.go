package core

import (
	"testing"
	"testing/fstest"
)

func TestHanziPinyinUsesOnlyMetadata(t *testing.T) {
	d, err := LoadBundledDictionary(fstest.MapFS{
		"wubi86/wubi.txt":    {Data: []byte("你\twq\n你\twqiy\n泥\tinxn\n拟\trnyw\n年\trhfk\n呢\tknxn\n你好\twqvb\n")},
		"wubi86/pinyin.txt":  {Data: []byte("你好\tnihao\n呢\tni\n")},
		"metadata/hanzi.tsv": {Data: []byte("hanzi\tstandard_level\tpinyin\n泥\t2\tni\n你\t1\tni\n拟\t1\tni\n年\t1\tnian\n呢\t1\tne\n重\t1\tzhong,chong\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	values := d.LookupHanziPinyin("ni")
	if len(values) != 4 || values[0].Text != "你" || values[0].Hint != "wqiy" || !values[0].Exact || values[2].Text != "泥" || values[3].Text != "年" || values[3].Exact {
		t.Fatalf("单字元数据、全码及排序：%+v", values)
	}
	for _, reading := range []string{"zhong", "chong"} {
		values := d.LookupHanziPinyin(reading)
		if len(values) != 1 || values[0].Text != "重" || values[0].Hint != "" {
			t.Fatalf("多音字或缺少五笔码仍可查：%s: %+v", reading, values)
		}
	}
	if values := d.LookupHanziPinyin("nihao"); len(values) != 0 {
		t.Fatalf("不能混入词语：%+v", values)
	}
}
