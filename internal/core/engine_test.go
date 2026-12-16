package core

import (
	"strings"
	"testing"
)

func testEngine() *Engine {
	return NewEngine(func(mode Mode, code string) []Candidate {
		if mode == Pinyin && code == "ni" {
			return []Candidate{{"你", "wq", true}}
		}
		if mode == Wubi && code == "a" {
			return []Candidate{{"工", "", true}, {"式", "a", false}, {"戒", "k", false}, {"芽", "h", false}, {"苇", "f", false}, {"花", "w", false}}
		}
		return nil
	})
}
func typeText(e *Engine, text string) Result {
	var result Result
	for _, c := range text {
		result = e.Handle(Event{Key: Text, Text: string(c)})
	}
	return result
}
func TestInputSequences(t *testing.T) {
	cases := []struct {
		name, input string
		keys        []Event
		commit      string
	}{
		{"next page", "a.", []Event{{Key: Text, Text: "1"}}, "花"},
		{"down", "a", []Event{{Key: Down}, {Key: Space}}, "式"},
		{"raw unknown", "zzzzz", []Event{{Key: Space}}, "zzzzz"},
		{"raw English word", "OpenAI2026's-test", []Event{{Key: Enter}}, "OpenAI2026's-test"},
		{"temporary pinyin", ";ni", []Event{{Key: Space}}, "你"},
		{"empty temporary", ";", []Event{{Key: Enter}}, "；"},
		{"punctuation", "a", []Event{{Key: Text, Text: "!"}}, "工！"},
		{"shortcut commits before passthrough", "a", []Event{{Key: Text, Text: "c", Shortcut: true}}, "工"},
		{"tab commits before passthrough", "a", []Event{{Key: Tab}}, "工"},
		{"other commits before passthrough", "a", []Event{{Key: Other}}, "工"},
		{"explicit mode preserves code", "a", []Event{{Key: LeftShift}}, "a"},
		{"escape", "a", []Event{{Key: Escape}}, ""},
		{"unicode", "U+1F600", []Event{{Key: Space}}, "😀"},
		{"tones", "p?ni3 hao3", []Event{{Key: Enter}}, "nǐ hǎo"},
		{"literal tab", "z", []Event{{Key: Tab}}, "\t"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			e := testEngine()
			for _, c := range tt.input {
				event := Event{Key: Text, Text: string(c)}
				if c == ' ' {
					event = Event{Key: Space}
				}
				e.Handle(event)
			}
			var commit string
			for _, event := range tt.keys {
				commit += e.Handle(event).Commit
			}
			if commit != tt.commit {
				t.Fatalf("commit=%q, want %q", commit, tt.commit)
			}
			if e.Code() != "" {
				t.Fatalf("composition was not cleared: %q", e.Code())
			}
		})
	}
}
func TestModeStateAndLearning(t *testing.T) {
	e := testEngine()
	var learned []string
	e.OnConfirm(func(s string) { learned = append(learned, s) })
	typeText(e, "a")
	if e.Handle(Event{Key: Space}).Commit != "工" {
		t.Fatal("selection")
	}
	typeText(e, "unknown")
	e.Handle(Event{Key: Enter})
	typeText(e, "a")
	e.Handle(Event{Key: LeftShift})
	if strings.Join(learned, ",") != "工" {
		t.Fatalf("learned unconfirmed text: %v", learned)
	}
	e.Handle(Event{Key: RightShift})
	e.Handle(Event{Key: LeftShift})
	fresh := testEngine()
	if !fresh.RestoreMode(e.ModeState()) || fresh.Mode() != English {
		t.Fatal("mode restore")
	}
	fresh.Handle(Event{Key: LeftShift})
	if fresh.Mode() != Pinyin {
		t.Fatal("previous Chinese mode")
	}
	fresh.Handle(Event{Key: RightShift})
	typeText(fresh, ";")
	if fresh.ModeState().Current != Wubi {
		t.Fatal("temporary mode escaped into persistent state")
	}
	if fresh.RestoreMode(ModeState{}) {
		t.Fatal("restored mode during composition")
	}
}
func TestDecimalAndQuoteContext(t *testing.T) {
	e := testEngine()
	var document []rune
	press := func(event Event) {
		r := e.Handle(event)
		document = append(document, []rune(r.Commit)...)
		if !r.Handled && event.Key == Text {
			document = append(document, []rune(event.Text)...)
		}
		if !r.Handled && event.Key == Backspace && len(document) > 0 {
			document = document[:len(document)-1]
		}
	}
	for _, c := range "3.14" {
		press(Event{Key: Text, Text: string(c)})
	}
	if string(document) != "3.14" {
		t.Fatal(string(document))
	}
	press(Event{Key: Text, Text: "."})
	press(Event{Key: Backspace})
	press(Event{Key: Text, Text: "."})
	if string(document) != "3.14。" {
		t.Fatal(string(document))
	}
	e.Discard()
	if typeText(e, "\"").Commit != "“" || typeText(e, "\"").Commit != "”" {
		t.Fatal("paired quotes")
	}
	e.Deactivate()
	if r := typeText(e, "\""); r.Commit != "“" || r.Hint != "左" {
		t.Fatal("quote reset", r)
	}
}
func TestDeactivateAndSpecialValidation(t *testing.T) {
	e := testEngine()
	typeText(e, "a")
	if e.Deactivate().Commit != "工" {
		t.Fatal("deactivate did not select")
	}
	for _, input := range []string{"u+1F600", "p?ni3"} {
		typeText(e, input)
		if e.Deactivate().Commit != "" {
			t.Fatal("deactivate committed special input")
		}
	}
	typeText(e, "u+D800")
	if r := e.Handle(Event{Key: Enter}); !r.Beep || r.Commit != "" || e.Code() != "u+D800" {
		t.Fatal(r)
	}
	e.Discard()
	typeText(e, "p?"+strings.Repeat("a", 128))
	if !typeText(e, "a").Beep || len(e.Code()) != 130 {
		t.Fatal("special input length limit")
	}
}
func TestSpecialConversions(t *testing.T) {
	for input, want := range map[string]string{"ni3 hao3": "nǐ hǎo", "lv4": "lǜ", "shui3": "shuǐ", "liu2": "liú", "OU3": "ǑU", "m2": "ḿ", "ng3": "ňg", "n1": "n̄", "hm4": "hm̀", "nu:3": ""} {
		got, ok := PinyinTones(input)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q/%v, want %q", input, got, ok, want)
		}
	}
	for _, input := range []string{"", "ni", "3", "ni3 ", " ni3", "ni3''hao3", "ni0", "ni6", "ni33"} {
		if _, ok := PinyinTones(input); ok {
			t.Errorf("accepted %q", input)
		}
	}
	for _, input := range []string{"", "D800", "110000", "-1", "+1", "0x41", "0000041"} {
		if _, ok := UnicodeCodepoint(input); ok {
			t.Errorf("accepted %q", input)
		}
	}
}
