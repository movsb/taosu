#include "file_io.h"
#include <atomic>
#include <chrono>
#include <fstream>
#include <stdexcept>
#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#endif
namespace taosu {
std::string read_optional_file(const std::filesystem::path &path) {
	if (std::filesystem::exists(path) &&
		!std::filesystem::is_regular_file(path))
		throw std::runtime_error("路径不是普通文件");
	std::ifstream input(path, std::ios::binary);
	if (!input) {
		if (!std::filesystem::exists(path))
			return {};
		throw std::runtime_error("无法读取文件：" + path.u8string());
	}
	std::string text((std::istreambuf_iterator<char>(input)), {});
	if (input.bad())
		throw std::runtime_error("读取文件失败：" + path.u8string());
	return text;
}
void atomic_write(const std::filesystem::path &path, const std::string &text) {
	std::filesystem::create_directories(path.parent_path());
	static std::atomic<uint64_t> serial{0};
	auto temporary = path;
	temporary +=
		".tmp-" +
		std::to_string(
			std::chrono::steady_clock::now().time_since_epoch().count()) +
		"-" + std::to_string(serial++);
	try {
		{
			std::ofstream output(temporary, std::ios::binary | std::ios::trunc);
			output.write(text.data(),
						 static_cast<std::streamsize>(text.size()));
			output.close();
			if (!output)
				throw std::runtime_error("写入临时文件失败");
		}
#ifdef _WIN32
		if (!MoveFileExW(temporary.c_str(), path.c_str(),
						 MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH))
			throw std::runtime_error("替换文件失败");
#else
		std::filesystem::rename(temporary, path);
#endif
	} catch (...) {
		std::error_code error;
		std::filesystem::remove(temporary, error);
		throw;
	}
}
} // namespace taosu
