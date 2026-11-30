#pragma once
#include <map>
#include <string>
#include <variant>
#include <vector>
namespace taosu {
struct Json {
	struct Number {
		std::string text;
	};
	using Array = std::vector<Json>;
	using Object = std::map<std::string, Json>;
	std::variant<std::nullptr_t, bool, Number, std::string, Array, Object>
		value = nullptr;
	const Object &object() const { return std::get<Object>(value); }
	const Array &array() const { return std::get<Array>(value); }
	const std::string &string() const { return std::get<std::string>(value); }
	static Json parse(const std::string &input);
};
std::string json_string(const std::string &text);
} // namespace taosu
