#include "json.h"
#include "text.h"
#include <stdexcept>
namespace taosu {
namespace {
class Parser {
	const std::string &s;
	size_t i = 0;
	[[noreturn]] void fail() const {
		throw std::invalid_argument("无效 JSON，字节位置 " + std::to_string(i));
	}
	void space() {
		while (i < s.size() &&
			   (s[i] == ' ' || s[i] == '\n' || s[i] == '\r' || s[i] == '\t'))
			++i;
	}
	bool take(char c) {
		space();
		if (i < s.size() && s[i] == c) {
			++i;
			return true;
		}
		return false;
	}
	void require(char c) {
		if (!take(c))
			fail();
	}
	char16_t hex() {
		unsigned value = 0;
		for (int n = 0; n < 4; ++n) {
			if (i == s.size())
				fail();
			char c = s[i++];
			int d = c >= '0' && c <= '9'   ? c - '0'
					: c >= 'a' && c <= 'f' ? c - 'a' + 10
					: c >= 'A' && c <= 'F' ? c - 'A' + 10
										   : -1;
			if (d < 0)
				fail();
			value = value * 16 + d;
		}
		return static_cast<char16_t>(value);
	}
	std::string string() {
		require('"');
		std::string output;
		while (i < s.size()) {
			unsigned char c = static_cast<unsigned char>(s[i++]);
			if (c == '"') {
				(void)from_utf8(output);
				return output;
			}
			if (c < 0x20)
				fail();
			if (c != '\\') {
				output += static_cast<char>(c);
				continue;
			}
			if (i == s.size())
				fail();
			switch (s[i++]) {
			case '"':
				output += '"';
				break;
			case '\\':
				output += '\\';
				break;
			case '/':
				output += '/';
				break;
			case 'b':
				output += '\b';
				break;
			case 'f':
				output += '\f';
				break;
			case 'n':
				output += '\n';
				break;
			case 'r':
				output += '\r';
				break;
			case 't':
				output += '\t';
				break;
			case 'u': {
				std::u16string units(1, hex());
				if (units[0] >= 0xd800 && units[0] <= 0xdbff) {
					if (s.size() - i < 2 || s[i] != '\\' || s[i + 1] != 'u')
						fail();
					i += 2;
					units += hex();
				}
				output += to_utf8(units);
				break;
			}
			default:
				fail();
			}
		}
		fail();
	}
	Json value(unsigned depth) {
		if (depth > 64)
			fail();
		space();
		if (i == s.size())
			fail();
		Json out;
		if (s[i] == '"') {
			out.value = string();
			return out;
		}
		if (take('{')) {
			Json::Object object;
			if (!take('}')) {
				do {
					auto key = string();
					require(':');
					if (!object.emplace(key, value(depth + 1)).second)
						fail();
				} while (take(','));
				require('}');
			}
			out.value = std::move(object);
			return out;
		}
		if (take('[')) {
			Json::Array array;
			if (!take(']')) {
				do {
					array.push_back(value(depth + 1));
				} while (take(','));
				require(']');
			}
			out.value = std::move(array);
			return out;
		}
		for (const auto &literal :
			 {std::string("true"), std::string("false"), std::string("null")}) {
			if (s.compare(i, literal.size(), literal) == 0) {
				i += literal.size();
				if (literal != "null")
					out.value = literal == "true";
				return out;
			}
		}
		size_t start = i;
		if (s[i] == '-')
			++i;
		if (i == s.size())
			fail();
		if (s[i] == '0')
			++i;
		else {
			if (s[i] < '1' || s[i] > '9')
				fail();
			while (i < s.size() && s[i] >= '0' && s[i] <= '9')
				++i;
		}
		if (i < s.size() && s[i] == '.') {
			++i;
			size_t first = i;
			while (i < s.size() && s[i] >= '0' && s[i] <= '9')
				++i;
			if (first == i)
				fail();
		}
		if (i < s.size() && (s[i] == 'e' || s[i] == 'E')) {
			++i;
			if (i < s.size() && (s[i] == '+' || s[i] == '-'))
				++i;
			size_t first = i;
			while (i < s.size() && s[i] >= '0' && s[i] <= '9')
				++i;
			if (first == i)
				fail();
		}
		out.value = Json::Number{s.substr(start, i - start)};
		return out;
	}

  public:
	explicit Parser(const std::string &input) : s(input) {}
	Json parse() {
		auto result = value(0);
		space();
		if (i != s.size())
			fail();
		return result;
	}
};
} // namespace
Json Json::parse(const std::string &input) { return Parser(input).parse(); }
std::string json_string(const std::string &text) {
	(void)from_utf8(text);
	std::string out = "\"";
	const char *digits = "0123456789abcdef";
	for (unsigned char c : text) {
		if (c == '"' || c == '\\') {
			out += '\\';
			out += static_cast<char>(c);
		} else if (c < 0x20) {
			out += "\\u00";
			out += digits[c >> 4];
			out += digits[c & 15];
		} else
			out += static_cast<char>(c);
	}
	return out + '"';
}
} // namespace taosu
