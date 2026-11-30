#pragma once
#include <filesystem>
#include <string>
namespace taosu {
std::string read_optional_file(const std::filesystem::path &path);
void atomic_write(const std::filesystem::path &path, const std::string &text);
} // namespace taosu
