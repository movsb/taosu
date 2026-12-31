package unicodesearch

import "testing"

func TestSearch(t *testing.T) {
	for _, tc := range []struct {
		query, text, name string
	}{
		{"command", "⌘", "PLACE OF INTEREST SIGN"},
		{"CMD", "⌘", "PLACE OF INTEREST SIGN"},
		{"alt", "⌥", "OPTION KEY"},
		{"right arrow", "→", "RIGHTWARDS ARROW"},
		{"right arrow dashed", "⇢", "RIGHTWARDS DASHED ARROW"},
		{"U+4e00", "一", "CJK UNIFIED IDEOGRAPH-4E00"},
		{"⌘", "⌘", "PLACE OF INTEREST SIGN"},
		{"woman technologist", "👩‍💻", "woman technologist"},
		{"U+1F469 U+200D U+1F4BB", "👩‍💻", "woman technologist"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			results, err := Search(tc.query, 1)
			if err != nil || len(results) != 1 || results[0].Text != tc.text || results[0].Name != tc.name {
				t.Fatalf("Search(%q) = %+v, %v", tc.query, results, err)
			}
		})
	}
	results, err := Search("no such unicode query xqzz", 50)
	if err != nil || len(results) != 0 {
		t.Fatalf("unexpected results %+v, %v", results, err)
	}
	results, err = Search("U+2318", 50)
	if err != nil || len(results) != 1 || results[0].Text != "⌘" {
		t.Fatalf("code point lookup = %+v, %v", results, err)
	}
}

func TestEmojiGroups(t *testing.T) {
	groups, err := EmojiGroups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) < 8 {
		t.Fatalf("预期至少 8 个表情分组，实际 %d", len(groups))
	}
	if groups[0].Name != "Smileys & Emotion" || groups[0].Emojis[0] != "😀" {
		t.Fatalf("首组或首项不符：%q %q", groups[0].Name, groups[0].Emojis[0])
	}
	total := 0
	seen := make(map[string]bool)
	for _, group := range groups {
		if group.Name == "" || len(group.Emojis) == 0 {
			t.Fatalf("空分组：%+v", group)
		}
		for _, emoji := range group.Emojis {
			if seen[emoji] {
				t.Fatalf("重复表情：%q", emoji)
			}
			seen[emoji] = true
			for _, r := range emoji {
				if r >= 0x1F3FB && r <= 0x1F3FF {
					t.Fatalf("不应包含肤色变体：%q", emoji)
				}
			}
			total++
		}
	}
	if total < 1000 || !seen["👩‍💻"] || !seen["🏳️‍🌈"] {
		t.Fatalf("表情数据不完整：%d", total)
	}
}
