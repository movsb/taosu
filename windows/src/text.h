#pragma once
#include <string>
namespace taosu {
std::u16string from_utf8(const std::string &text);
std::string to_utf8(const std::u16string &text);
} // namespace taosu
