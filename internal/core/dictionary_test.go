package core

import (
	"strings"
	"testing"
)

func TestDictionaryOrdering(t *testing.T) {
	d, err := ReadDictionary(strings.NewReader("\ufeff#词库\r\n工\ta\t10\n式\taa\t2\n花\taw\t50\n工\ta\t0\n你\twq\n你\twqiy\n你\tzq\n坏\tA!\n坏\tabcde\n"), strings.NewReader("你\tni\t5\n西安\txi an\t2\n先\txian\t10\n你好\tni hao\t100\n你\tni\t1\n"))
	if err != nil {
		t.Fatal(err)
	}
	w := d.Lookup(Wubi, "a")
	if len(w) != 3 || w[0].Text != "工" || w[1].Text != "花" || w[2].Text != "式" || !w[0].Exact || w[1].Exact || w[1].Hint != "w" {
		t.Fatalf("%+v", w)
	}
	p := d.Lookup(Pinyin, "ni")
	if len(p) != 2 || p[0].Text != "你" || p[0].Hint != "wq" || !p[0].Exact || p[1].Text != "你好" || p[1].Exact {
		t.Fatalf("%+v", p)
	}
	p = d.Lookup(Pinyin, "xi'a")
	if len(p) != 1 || p[0].Text != "西安" || p[0].Exact {
		t.Fatalf("syllable separation: %+v", p)
	}
	if trailing := d.Lookup(Pinyin, "xi'"); len(trailing) != 1 || trailing[0].Text != "西安" {
		t.Fatal("trailing syllable boundary", trailing)
	}
	if len(d.Lookup(Pinyin, "xi'an")) != 1 {
		t.Fatal("exact syllable match")
	}
	if len(d.Lookup(Wubi, "A")) != 0 || len(d.Lookup(English, "a")) != 0 || len(d.Lookup(Wubi, "abcde")) != 0 {
		t.Fatal("invalid input")
	}
	if !d.Contains("你") || strings.Join(d.Readings('你'), ",") != "ni" {
		t.Fatal("reverse indices")
	}
}

func TestTextDictionaryCompatibility(t *testing.T) {
	d, err := ReadDictionary(strings.NewReader("甲\tAAAA\t2%\n乙\taaaa\t10%\n"), strings.NewReader("甲\tjia\t2%\n乙\tyi\t10%\n"))
	if err != nil {
		t.Fatal(err)
	}
	values := d.Lookup(Wubi, "aaaa")
	if len(values) != 2 || values[0].Text != "乙" || values[1].Text != "甲" {
		t.Fatal(values)
	}
}
