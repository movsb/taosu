#pragma once
#include <string>
#include <vector>
namespace taosu {
std::u16string from_utf8(const std::string &text);
std::string to_utf8(const std::u16string &text);
std::vector<std::u16string> characters(const std::u16string &text);
bool is_hanzi(const std::u16string &text);
} // namespace taosu
