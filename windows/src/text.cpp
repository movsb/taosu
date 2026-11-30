#include "text.h"
#include <cstdint>
#include <stdexcept>
namespace taosu {
namespace {
void append(std::u16string &out, uint32_t value) {
	if (value > 0x10ffff || (value >= 0xd800 && value <= 0xdfff))
		throw std::range_error("无效 Unicode 字符");
	if (value <= 0xffff)
		out += static_cast<char16_t>(value);
	else {
		value -= 0x10000;
		out += static_cast<char16_t>(0xd800 + (value >> 10));
		out += static_cast<char16_t>(0xdc00 + (value & 1023));
	}
}
} // namespace
std::u16string from_utf8(const std::string &text) {
	std::u16string out;
	for (size_t i = 0; i < text.size();) {
		auto first = static_cast<unsigned char>(text[i++]);
		uint32_t value;
		size_t extra;
		uint32_t minimum;
		if (first < 0x80) {
			value = first;
			extra = 0;
			minimum = 0;
		} else if (first >= 0xc2 && first <= 0xdf) {
			value = first & 31;
			extra = 1;
			minimum = 0x80;
		} else if (first >= 0xe0 && first <= 0xef) {
			value = first & 15;
			extra = 2;
			minimum = 0x800;
		} else if (first >= 0xf0 && first <= 0xf4) {
			value = first & 7;
			extra = 3;
			minimum = 0x10000;
		} else
			throw std::range_error("无效 UTF-8");
		if (text.size() - i < extra)
			throw std::range_error("不完整 UTF-8");
		for (size_t n = 0; n < extra; ++n) {
			auto c = static_cast<unsigned char>(text[i++]);
			if ((c & 0xc0) != 0x80)
				throw std::range_error("无效 UTF-8 续字节");
			value = (value << 6) | (c & 63);
		}
		if (value < minimum)
			throw std::range_error("过长 UTF-8 编码");
		append(out, value);
	}
	return out;
}
std::string to_utf8(const std::u16string &text) {
	std::string out;
	for (size_t i = 0; i < text.size(); ++i) {
		uint32_t value = text[i];
		if (value >= 0xd800 && value <= 0xdbff) {
			if (++i >= text.size() || text[i] < 0xdc00 || text[i] > 0xdfff)
				throw std::range_error("无效 UTF-16");
			value = 0x10000 + ((value - 0xd800) << 10) + text[i] - 0xdc00;
		} else if (value >= 0xdc00 && value <= 0xdfff)
			throw std::range_error("无效 UTF-16");
		if (value < 0x80)
			out += static_cast<char>(value);
		else if (value < 0x800) {
			out += static_cast<char>(0xc0 | (value >> 6));
			out += static_cast<char>(0x80 | (value & 63));
		} else if (value < 0x10000) {
			out += static_cast<char>(0xe0 | (value >> 12));
			out += static_cast<char>(0x80 | ((value >> 6) & 63));
			out += static_cast<char>(0x80 | (value & 63));
		} else {
			out += static_cast<char>(0xf0 | (value >> 18));
			out += static_cast<char>(0x80 | ((value >> 12) & 63));
			out += static_cast<char>(0x80 | ((value >> 6) & 63));
			out += static_cast<char>(0x80 | (value & 63));
		}
	}
	return out;
}
std::vector<std::u16string> characters(const std::u16string &text) {
	(void)to_utf8(text);
	std::vector<std::u16string> result;
	for (size_t i = 0; i < text.size(); ++i) {
		size_t length = text[i] >= 0xd800 && text[i] <= 0xdbff ? 2 : 1;
		result.push_back(text.substr(i, length));
		i += length - 1;
	}
	return result;
}
bool is_hanzi(const std::u16string &text) {
	if (text.empty())
		return false;
	for (const auto &c : characters(text)) {
		uint32_t v = c[0];
		if (c.size() == 2)
			v = 0x10000 + ((v - 0xd800) << 10) + c[1] - 0xdc00;
		if (!((v >= 0x3400 && v <= 0x4dbf) || (v >= 0x4e00 && v <= 0x9fff) ||
			  (v >= 0x20000 && v <= 0x323af)))
			return false;
	}
	return true;
}
} // namespace taosu
