#include "manual_readings.h"
#include "text.h"
#include <limits>
#include <set>
#include <stdexcept>
namespace taosu {
ManualReadings::ManualReadings(const std::u16string &word,
							   const Lookup &lookup) {
	if (!is_hanzi(word))
		throw std::invalid_argument("请输入汉字词语");
	count_ = 1;
	for (const auto &character : characters(word)) {
		std::vector<std::string> options;
		std::set<std::string> seen;
		for (const auto &reading : lookup(character)) {
			if (!reading.empty() &&
				reading.find_first_not_of("abcdefghijklmnopqrstuvwxyz") ==
					std::string::npos &&
				seen.insert(reading).second)
				options.push_back(reading);
		}
		if (options.empty())
			throw std::invalid_argument("找不到「" + to_utf8(character) +
										"」的拼音");
		if (count_ > std::numeric_limits<size_t>::max() / options.size())
			throw std::overflow_error("拼音组合过多，请缩短词语");
		count_ *= options.size();
		syllables_.push_back(std::move(options));
	}
}
std::string ManualReadings::at(size_t index) const {
	if (index >= count_)
		throw std::out_of_range("无效读音索引");
	std::vector<std::string> values(syllables_.size());
	for (size_t i = syllables_.size(); i-- > 0;) {
		values[i] = syllables_[i][index % syllables_[i].size()];
		index /= syllables_[i].size();
	}
	std::string result;
	for (const auto &value : values) {
		if (!result.empty())
			result += ' ';
		result += value;
	}
	return result;
}
} // namespace taosu
