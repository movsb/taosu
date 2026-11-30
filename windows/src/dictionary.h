#pragma once
#include "input_engine.h"
#include "merge_report.h"
#include <filesystem>
#include <istream>
#include <map>

namespace taosu {
// Immutable after construction; construct a replacement before swapping on
// reload.
class UserData;
class Dictionary {
  public:
	static Dictionary load(const std::filesystem::path &wubi,
						   const std::filesystem::path &pinyin);
	static Dictionary read(std::istream &wubi, std::istream &pinyin);
	std::vector<Candidate> lookup(Mode mode, const std::string &code) const;
	std::vector<std::string> readings(const std::u16string &character) const;
	void apply_user_data(const UserData &data, bool merge_pinyin = true);
	bool contains(const std::u16string &word) const {
		return std::any_of(wubi_.begin(), wubi_.end(),
						   [&](const Row &r) { return r.text == word; });
	}
	const MergeReport &merge_report() const { return report_; }
	void retain_report_examples() { report_.retain_examples(); }
	size_t wubi_size() const { return wubi_.size(); }
	size_t pinyin_size() const { return pinyin_.size(); }

  private:
	struct Row {
		std::string code;
		std::u16string text;
		size_t order;
		std::string spelling;
		double weight = 0;
	};
	std::vector<Row> wubi_, pinyin_;
	std::map<std::u16string, std::string> reverse_;
	std::map<std::u16string, double> completion_weights_;
	bool merged_ = false;
	MergeReport report_;
	static std::vector<Row> parse(std::istream &, bool pinyin);
};
} // namespace taosu
