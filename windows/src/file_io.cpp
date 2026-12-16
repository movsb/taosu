#include "file_io.h"
#include <fstream>
#include <stdexcept>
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
} // namespace taosu
