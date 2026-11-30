#include "merge_report.h"
#include "file_io.h"
#include "json.h"
#include "text.h"
#include <iomanip>
#include <locale>
#include <sstream>
namespace taosu {
void MergeReport::write(const std::filesystem::path &directory) const {
	std::ostringstream json;
	json.imbue(std::locale::classic());
	json << std::setprecision(17);
	auto word = [](const std::u16string &text) {
		return json_string(to_utf8(text));
	};
	json << "{\"merge_enabled\":" << (enabled ? "true" : "false")
		 << ",\"original_entries\":" << original_entries
		 << ",\"merged_entries\":" << merged_entries
		 << ",\"added_phrases\":" << added_phrases
		 << ",\"skipped_phrases\":" << skipped_phrases
		 << ",\"protected_short_codes\":" << protected_short_codes
		 << ",\"changed_first_candidates\":" << changed_first_candidates
		 << ",\"new_phrases\":[";
	bool first = true;
	for (const auto &item : added) {
		if (!first)
			json << ',';
		first = false;
		json << "{\"word\":" << word(item.word)
			 << ",\"code\":" << json_string(item.code)
			 << ",\"frequency\":" << item.frequency << ",\"roots\":{";
		bool root_first = true;
		for (const auto &root : item.roots) {
			if (!root_first)
				json << ',';
			root_first = false;
			json << word(root.first) << ':' << json_string(root.second);
		}
		json << "}}";
	}
	json << "],\"skipped\":[";
	first = true;
	for (const auto &item : skipped) {
		if (!first)
			json << ',';
		first = false;
		json << "{\"word\":" << word(item.word) << ",\"missing_characters\":[";
		for (size_t i = 0; i < item.missing.size(); ++i) {
			if (i)
				json << ',';
			json << word(item.missing[i]);
		}
		json << "]}";
	}
	json << "],\"first_candidate_changes\":[";
	first = true;
	for (const auto &item : changes) {
		if (!first)
			json << ',';
		first = false;
		json << "{\"code\":" << json_string(item.code)
			 << ",\"before\":" << word(item.before)
			 << ",\"after\":" << word(item.after)
			 << ",\"before_frequency\":" << item.before_frequency
			 << ",\"after_frequency\":" << item.after_frequency << '}';
	}
	json << "]}\n";
	atomic_write(directory / "dictionary-merge-report.json", json.str());
	std::ostringstream markdown;
	markdown << "# 五笔与拼音词库合并报告\n\n- 自动补词："
			 << (enabled ? "开启" : "关闭") << "\n- 原五笔词条："
			 << original_entries << "\n- 新增词语：" << added_phrases
			 << "\n- 跳过词语：" << skipped_phrases << "\n- 保留顺序的简码组："
			 << protected_short_codes << "\n- 首选词发生变化的全码组："
			 << changed_first_candidates
			 << "\n\n| 新增词语 | 五笔编码 |\n| --- | --- |\n";
	for (size_t i = 0; i < added.size() && i < 30; ++i)
		markdown << "| " << to_utf8(added[i].word) << " | " << added[i].code
				 << " |\n";
	markdown << "\n完整记录、单字编码和跳过原因见同名 JSON 文件。\n";
	atomic_write(directory / "dictionary-merge-report.md", markdown.str());
}
void MergeReport::retain_examples() {
	if (added.size() > 30)
		added.resize(30);
	if (skipped.size() > 30)
		skipped.resize(30);
	if (changes.size() > 30)
		changes.resize(30);
	added.shrink_to_fit();
	skipped.shrink_to_fit();
	changes.shrink_to_fit();
}
} // namespace taosu
