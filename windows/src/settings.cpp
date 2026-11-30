#include "settings.h"
#include "json.h"
#include <fstream>
#include <stdexcept>
namespace taosu {
Settings Settings::load(const std::filesystem::path &path) {
	if (std::filesystem::exists(path) &&
		!std::filesystem::is_regular_file(path))
		throw std::runtime_error("设置路径不是普通文件");
	std::ifstream input(path, std::ios::binary);
	if (!input) {
		if (!std::filesystem::exists(path))
			return {};
		throw std::runtime_error("无法读取设置");
	}
	std::string text((std::istreambuf_iterator<char>(input)), {});
	if (input.bad())
		throw std::runtime_error("读取设置失败");
	if (text.compare(0, 3, "\xef\xbb\xbf") == 0)
		text.erase(0, 3);
	auto json = Json::parse(text);
	const auto &object = json.object();
	Settings result;
	auto it = object.find("mergePinyinIntoWubi");
	if (it != object.end() &&
		!std::holds_alternative<std::nullptr_t>(it->second.value))
		result.merge_pinyin_into_wubi = std::get<bool>(it->second.value);
	return result;
}
} // namespace taosu
