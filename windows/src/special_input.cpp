#include "special_input.h"
#include <cstdint>
namespace taosu {
std::optional<std::u16string> unicode_codepoint(const std::string &code) {
	if (code.empty() || code.size() > 6)
		return {};
	uint32_t value = 0;
	for (char c : code) {
		int digit = c >= '0' && c <= '9'   ? c - '0'
					: c >= 'a' && c <= 'f' ? c - 'a' + 10
					: c >= 'A' && c <= 'F' ? c - 'A' + 10
										   : -1;
		if (digit < 0)
			return {};
		value = value * 16 + digit;
	}
	if (value > 0x10ffff || (value >= 0xd800 && value <= 0xdfff))
		return {};
	if (value <= 0xffff)
		return std::u16string(1, static_cast<char16_t>(value));
	value -= 0x10000;
	return std::u16string{static_cast<char16_t>(0xd800 + (value >> 10)),
						  static_cast<char16_t>(0xdc00 + (value & 1023))};
}
std::optional<std::u16string> pinyin_tones(const std::string &text) {
	const std::u16string vowels = u"aeiouüAEIOUÜ";
	const std::u16string marked[] = {u"āáǎàa", u"ēéěèe", u"īíǐìi", u"ōóǒòo",
									 u"ūúǔùu", u"ǖǘǚǜü", u"ĀÁǍÀA", u"ĒÉĚÈE",
									 u"ĪÍǏÌI", u"ŌÓǑÒO", u"ŪÚǓÙU", u"ǕǗǙǛÜ"};
	std::u16string output, syllable;
	for (char c : text) {
		if (c == ' ' || c == '\'') {
			if (!syllable.empty() || output.empty() || output.back() == u' ' ||
				output.back() == u'\'')
				return {};
			output += static_cast<char16_t>(c);
		} else if (c >= '1' && c <= '5') {
			size_t position = syllable.find_first_of(u"aA");
			if (position == std::u16string::npos)
				position = syllable.find_first_of(u"eE");
			if (position == std::u16string::npos) {
				for (size_t i = 0; i + 1 < syllable.size(); ++i)
					if ((syllable[i] == u'o' || syllable[i] == u'O') &&
						(syllable[i + 1] == u'u' || syllable[i + 1] == u'U')) {
						position = i;
						break;
					}
			}
			if (position == std::u16string::npos)
				position = syllable.find_last_of(vowels);
			if (position == std::u16string::npos) {
				std::u16string lower = syllable;
				for (auto &ch : lower)
					if (ch >= u'A' && ch <= u'Z')
						ch += 32;
				if (lower != u"m" && lower != u"n" && lower != u"ng" &&
					lower != u"hm" && lower != u"hng")
					return {};
				position = syllable.find_first_of(u"mnMN");
				const char16_t marks[] = {0x304, 0x301, 0x30c, 0x300};
				if (c != '5')
					syllable.insert(position + 1, 1, marks[c - '1']);
			} else
				syllable[position] =
					marked[vowels.find(syllable[position])][c - '1'];
			output += syllable;
			syllable.clear();
		} else if ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'))
			syllable += c == 'v'   ? u'ü'
						: c == 'V' ? u'Ü'
								   : static_cast<char16_t>(c);
		else
			return {};
	}
	if (!syllable.empty() || output.empty() || output.back() == u' ' ||
		output.back() == u'\'')
		return {};
	return output;
}
} // namespace taosu
