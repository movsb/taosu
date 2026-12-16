#pragma once
#include <filesystem>
#include <string>
namespace taosu {
std::string read_optional_file(const std::filesystem::path &path);
} // namespace taosu
