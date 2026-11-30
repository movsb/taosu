#pragma once
#include "input_engine.h"
#include <chrono>
#include <filesystem>
#include <map>
#include <set>
namespace taosu {
// File formats match macOS. Scheduling and reporting errors belong to the host.
class UserData {
  public:
	using Clock = std::chrono::steady_clock;
	static UserData load(const std::filesystem::path &directory);
	bool excluded(const std::u16string &word,
				  const std::string &code = {}) const;
	void record(const std::u16string &word,
				Clock::time_point now = Clock::now());
	bool save_due(Clock::time_point now = Clock::now()) const;
	void save();
	const std::vector<std::string> &issues() const { return issues_; }
	uint64_t revision() const { return revision_; }
	void bump_revision() { ++revision_; }
	void preserve_usage(const UserData &previous);
	void add_manual(const std::u16string &word, const std::string &reading);
	void exclude(const std::u16string &word, const std::string &code = {});
	void rank(std::vector<Candidate> &candidates, Mode mode,
			  const std::string &code) const;
	const std::map<std::u16string, std::string> &manual() const {
		return manual_;
	}

  private:
	std::filesystem::path directory_;
	std::set<std::u16string> excluded_words_;
	std::set<std::pair<std::u16string, std::string>> excluded_codes_;
	std::map<std::u16string, uint64_t> counts_, pending_;
	std::map<std::u16string, std::string> manual_;
	std::vector<std::string> issues_;
	uint64_t revision_ = 0;
	bool dirty_ = false;
	Clock::time_point last_record_{};
};
} // namespace taosu
