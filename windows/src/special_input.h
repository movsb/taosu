#pragma once
#include <optional>
#include <string>
namespace taosu {
std::optional<std::u16string> unicode_codepoint(const std::string &code);
std::optional<std::u16string> pinyin_tones(const std::string &text);
} // namespace taosu
