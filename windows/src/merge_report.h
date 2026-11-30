#pragma once
#include <filesystem>
#include <map>
#include <string>
#include <vector>
namespace taosu {
struct MergeReport {
	struct Added {
		std::u16string word;
		std::string code;
		double frequency = 0;
		std::map<std::u16string, std::string> roots;
	};
	struct Skipped {
		std::u16string word;
		std::vector<std::u16string> missing;
	};
	struct Change {
		std::string code;
		std::u16string before, after;
		double before_frequency = 0, after_frequency = 0;
	};
	size_t original_entries = 0, merged_entries = 0, protected_short_codes = 0,
		   added_phrases = 0, skipped_phrases = 0, changed_first_candidates = 0;
	bool enabled = true;
	std::vector<Added> added;
	std::vector<Skipped> skipped;
	std::vector<Change> changes;
	void write(const std::filesystem::path &directory) const;
	void retain_examples();
};
} // namespace taosu
