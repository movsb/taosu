package core

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

func UnicodeCodepoint(code string) (string, bool) {
	if code == "" || len(code) > 6 || strings.Trim(code, "0123456789abcdefABCDEF") != "" {
		return "", false
	}
	v, err := strconv.ParseUint(code, 16, 32)
	if err != nil || !utf8.ValidRune(rune(v)) {
		return "", false
	}
	return string(rune(v)), true
}

// PinyinTones accepts complete, numbered syllables, preserving case and separators.
func PinyinTones(text string) (string, bool) {
	vowels := []rune("aeiouüAEIOUÜ")
	marked := []string{"āáǎàa", "ēéěèe", "īíǐìi", "ōóǒòo", "ūúǔùu", "ǖǘǚǜü", "ĀÁǍÀA", "ĒÉĚÈE", "ĪÍǏÌI", "ŌÓǑÒO", "ŪÚǓÙU", "ǕǗǙǛÜ"}
	var output, syllable []rune
	for _, c := range text {
		switch {
		case c == ' ' || c == '\'':
			if len(syllable) > 0 || len(output) == 0 || output[len(output)-1] == ' ' || output[len(output)-1] == '\'' {
				return "", false
			}
			output = append(output, c)
		case c >= '1' && c <= '5':
			position := -1
			for _, priority := range []string{"aA", "eE"} {
				for i, v := range syllable {
					if strings.ContainsRune(priority, v) {
						position = i
						break
					}
				}
				if position >= 0 {
					break
				}
			}
			if position < 0 {
				for i := 0; i+1 < len(syllable); i++ {
					if strings.ContainsRune("oO", syllable[i]) && strings.ContainsRune("uU", syllable[i+1]) {
						position = i
						break
					}
				}
			}
			if position < 0 {
				for i, v := range syllable {
					if strings.ContainsRune(string(vowels), v) {
						position = i
					}
				}
			}
			if position >= 0 {
				for i, v := range vowels {
					if syllable[position] == v {
						syllable[position] = []rune(marked[i])[c-'1']
						break
					}
				}
			} else {
				lower := strings.ToLower(string(syllable))
				if lower != "m" && lower != "n" && lower != "ng" && lower != "hm" && lower != "hng" {
					return "", false
				}
				if c != '5' {
					for i, v := range syllable {
						if strings.ContainsRune("mnMN", v) {
							mark := []rune{0x304, 0x301, 0x30c, 0x300}[c-'1']
							if c == '2' && (v == 'm' || v == 'M') {
								if v == 'm' {
									syllable[i] = 'ḿ'
								} else {
									syllable[i] = 'Ḿ'
								}
							} else if v == 'n' || v == 'N' {
								if v == 'n' {
									syllable[i] = []rune("nńňǹ")[c-'1']
								} else {
									syllable[i] = []rune("NŃŇǸ")[c-'1']
								}
								if c == '1' {
									syllable = append(syllable[:i+1], append([]rune{mark}, syllable[i+1:]...)...)
								}
							} else {
								syllable = append(syllable[:i+1], append([]rune{mark}, syllable[i+1:]...)...)
							}
							break
						}
					}
				}
			}
			output = append(output, syllable...)
			syllable = nil
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			if c == 'v' {
				c = 'ü'
			}
			if c == 'V' {
				c = 'Ü'
			}
			syllable = append(syllable, c)
		default:
			return "", false
		}
	}
	if len(syllable) > 0 || len(output) == 0 || output[len(output)-1] == ' ' || output[len(output)-1] == '\'' {
		return "", false
	}
	return string(output), true
}
