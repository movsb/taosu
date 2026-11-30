#pragma once
#include <filesystem>
namespace taosu {
struct Settings {
	bool merge_pinyin_into_wubi = true;
	static Settings load(const std::filesystem::path &file);
};
} // namespace taosu
