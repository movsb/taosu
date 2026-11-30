#pragma once
#include <functional>
#include <string>
#include <vector>
namespace taosu {
class ManualReadings {
  public:
	using Lookup =
		std::function<std::vector<std::string>(const std::u16string &)>;
	ManualReadings() = default;
	ManualReadings(const std::u16string &word, const Lookup &lookup);
	size_t size() const { return count_; }
	std::string at(size_t index) const;

  private:
	std::vector<std::vector<std::string>> syllables_;
	size_t count_ = 0;
};
} // namespace taosu
