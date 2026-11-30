#include "dictionary.h"
#include "text.h"
#include "user_data.h"
#include <cmath>
#include <fstream>
#include <set>
#include <sstream>
#include <stdexcept>

namespace taosu {
namespace {
std::string normalize(const std::string &input, bool pinyin) {
	std::string result;
	for (char c : input) {
		if (pinyin && (c == ' ' || c == '\''))
			continue;
		if (c < 'a' || c > 'z')
			return {};
		result += c;
	}
	return result;
}
std::string spelling(const std::string &input) {
	std::string result;
	bool separator = false;
	for (char c : input) {
		if (c == ' ' || c == '\'') {
			if (!result.empty())
				separator = true;
			continue;
		}
		if (c < 'a' || c > 'z')
			return {};
		if (separator)
			result += '\'';
		separator = false;
		result += c;
	}
	return result;
}

bool better_reverse(const std::string &candidate, const std::string &previous) {
	bool normal = candidate.front() != 'z',
		 old_normal = previous.front() != 'z';
	if (normal != old_normal)
		return normal;
	return candidate.size() != previous.size()
			   ? candidate.size() < previous.size()
			   : candidate < previous;
}

} // namespace
std::vector<Dictionary::Row> Dictionary::parse(std::istream &stream,
											   bool pinyin) {
	std::vector<Row> rows;
	std::string line;
	size_t order = 0;
	while (std::getline(stream, line)) {
		if (order == 0 && line.compare(0, 3, "\xef\xbb\xbf") == 0)
			line.erase(0, 3);
		++order;
		if (!line.empty() && line.back() == '\r')
			line.pop_back();
		if (line.empty() || line[0] == '#')
			continue;
		auto tab = line.find('\t');
		if (tab == std::string::npos || tab == 0)
			continue;
		auto end = line.find('\t', tab + 1);
		auto code = normalize(line.substr(tab + 1, end - tab - 1), pinyin);
		if (code.empty() || (!pinyin && code.size() > 4))
			continue;
		try {
			auto text = from_utf8(line.substr(0, tab));
			if (text.find(u'\0') != std::u16string::npos)
				continue;
			double weight = 0;
			if (end != std::string::npos) {
				try {
					size_t used = 0;
					auto value = line.substr(end + 1);
					weight = std::stod(value, &used);
					if (used != value.size() || !std::isfinite(weight))
						weight = 0;
				} catch (...) {
					weight = 0;
				}
			}
			rows.push_back(
				{std::move(code), std::move(text), order,
				 pinyin ? spelling(line.substr(tab + 1, end - tab - 1)) : "",
				 weight});
		} catch (const std::range_error &) { /* Skip malformed UTF-8 records. */
		}
	}
	if (stream.bad())
		throw std::runtime_error("读取词库失败");
	std::stable_sort(rows.begin(), rows.end(), [](const Row &a, const Row &b) {
		return a.code < b.code;
	});
	return rows;
}
Dictionary Dictionary::read(std::istream &wubi, std::istream &pinyin) {
	Dictionary result;
	result.wubi_ = parse(wubi, false);
	result.pinyin_ = parse(pinyin, true);
	std::vector<const Row *> original;
	for (const auto &row : result.wubi_)
		original.push_back(&row);
	std::sort(original.begin(), original.end(),
			  [](const Row *a, const Row *b) { return a->order < b->order; });
	for (const auto *row : original) {
		auto found = result.reverse_.find(row->text);
		if (found == result.reverse_.end() ||
			better_reverse(row->code, found->second))
			result.reverse_[row->text] = row->code;
	}
	return result;
}
Dictionary Dictionary::load(const std::filesystem::path &wubi,
							const std::filesystem::path &pinyin) {
	if (!std::filesystem::is_regular_file(wubi) ||
		!std::filesystem::is_regular_file(pinyin))
		throw std::runtime_error("词库路径不是普通文件");
	std::ifstream w(wubi, std::ios::binary), p(pinyin, std::ios::binary);
	if (!w || !p)
		throw std::runtime_error("无法打开五笔或拼音词库");
	auto result = read(w, p);
	if (result.wubi_.empty())
		throw std::runtime_error("没有有效的五笔词条");
	return result;
}
std::vector<std::string>
Dictionary::readings(const std::u16string &character) const {
	std::vector<const Row *> rows;
	for (const auto &row : pinyin_)
		if (row.text == character)
			rows.push_back(&row);
	std::sort(rows.begin(), rows.end(),
			  [](const Row *a, const Row *b) { return a->order < b->order; });
	std::vector<std::string> result;
	for (const auto *row : rows)
		if (std::find(result.begin(), result.end(), row->code) == result.end())
			result.push_back(row->code);
	return result;
}
void Dictionary::apply_user_data(const UserData &data, bool merge_pinyin) {
	size_t order = 0;
	for (const auto &row : pinyin_)
		order = std::max(order, row.order);
	for (const auto &item : data.manual()) {
		auto code = normalize(item.second, true);
		if (!code.empty())
			pinyin_.push_back(
				{code, item.first, ++order, spelling(item.second), 0});
	}
	merged_ = merge_pinyin;
	wubi_.erase(std::remove_if(wubi_.begin(), wubi_.end(),
							   [&](const Row &r) {
								   return data.excluded(r.text, r.code);
							   }),
				wubi_.end());
	pinyin_.erase(
		std::remove_if(pinyin_.begin(), pinyin_.end(),
					   [&](const Row &r) { return data.excluded(r.text); }),
		pinyin_.end());
	report_ = {};
	report_.enabled = merge_pinyin;
	std::set<std::pair<std::string, std::u16string>> unique_rows;
	wubi_.erase(std::remove_if(
					wubi_.begin(), wubi_.end(),
					[&](const Row &row) {
						return !unique_rows.insert({row.code, row.text}).second;
					}),
				wubi_.end());
	report_.original_entries = wubi_.size();
	std::map<std::string, Row> original_first;
	std::set<std::string> short_codes;
	for (const auto &row : wubi_) {
		if (row.code.size() < 4)
			short_codes.insert(row.code);
		auto found = original_first.find(row.code);
		if (found == original_first.end() ||
			row.weight > found->second.weight ||
			(row.weight == found->second.weight &&
			 row.order < found->second.order))
			original_first.insert_or_assign(row.code, row);
	}
	report_.protected_short_codes = short_codes.size();
	std::map<std::u16string, double> frequencies;
	for (const auto &row : pinyin_)
		frequencies[row.text] = std::max(frequencies[row.text], row.weight);
	if (merge_pinyin) {
		std::map<std::u16string, std::string> roots;
		std::set<std::u16string> existing;
		std::map<std::u16string, const Row *> priorities;
		for (const auto &row : wubi_) {
			existing.insert(row.text);
			// Surrogate pairs are one character and can be dictionary roots.
			bool single = row.text.size() == 1 ||
						  (row.text.size() == 2 && row.text[0] >= 0xd800 &&
						   row.text[0] <= 0xdbff);
			if (single && row.code.size() >= 2 && row.code[0] != 'z') {
				auto it = priorities.find(row.text);
				if (it == priorities.end() ||
					row.code.size() > it->second->code.size() ||
					(row.code.size() == it->second->code.size() &&
					 (row.weight > it->second->weight ||
					  (row.weight == it->second->weight &&
					   row.order < it->second->order)))) {
					priorities[row.text] = &row;
					roots[row.text] = row.code;
				}
			}
		}
		size_t worder = 0;
		for (const auto &row : wubi_)
			worder = std::max(worder, row.order);
		std::vector<const Row *> original_pinyin;
		for (const auto &row : pinyin_)
			original_pinyin.push_back(&row);
		std::sort(
			original_pinyin.begin(), original_pinyin.end(),
			[](const Row *a, const Row *b) { return a->order < b->order; });
		std::set<std::u16string> reported;
		for (const auto *source : original_pinyin) {
			const auto &row = *source;
			if (existing.count(row.text) || data.excluded(row.text))
				continue;
			if (!reported.insert(row.text).second ||
				characters(row.text).size() < 2)
				continue;
			std::vector<std::string> codes;
			std::set<std::u16string> missing;
			MergeReport::Added added{row.text, "", frequencies[row.text], {}};
			bool valid = true;
			for (size_t i = 0; i < row.text.size(); ++i) {
				size_t length =
					row.text[i] >= 0xd800 && row.text[i] <= 0xdbff ? 2 : 1;
				auto root = roots.find(row.text.substr(i, length));
				i += length - 1;
				if (root == roots.end() || !is_hanzi(root->first) ||
					root->second.size() < 2) {
					valid = false;
					missing.insert(row.text.substr(i + 1 - length, length));
					continue;
				}
				added.roots[root->first] = root->second;
				codes.push_back(root->second);
			}
			if (!valid) {
				report_.skipped.push_back(
					{row.text, {missing.begin(), missing.end()}});
				continue;
			}
			if (codes.size() < 2)
				continue;
			std::string code;
			if (codes.size() == 1)
				code = codes[0];
			else if (codes.size() == 2)
				code = codes[0].substr(0, 2) + codes[1].substr(0, 2);
			else if (codes.size() == 3)
				code = codes[0].substr(0, 1) + codes[1].substr(0, 1) +
					   codes[2].substr(0, 2);
			else
				code = codes[0].substr(0, 1) + codes[1].substr(0, 1) +
					   codes[2].substr(0, 1) + codes.back().substr(0, 1);
			if (data.excluded(row.text, code))
				continue;
			added.code = code;
			report_.added.push_back(std::move(added));
			wubi_.push_back({code, row.text, ++worder, "", 0});
			existing.insert(row.text);
		}
	}
	wubi_.erase(std::remove_if(wubi_.begin(), wubi_.end(),
							   [&](const Row &r) {
								   return data.excluded(r.text, r.code);
							   }),
				wubi_.end());
	pinyin_.erase(
		std::remove_if(pinyin_.begin(), pinyin_.end(),
					   [&](const Row &r) { return data.excluded(r.text); }),
		pinyin_.end());
	auto sort = [](std::vector<Row> &rows) {
		std::stable_sort(
			rows.begin(), rows.end(),
			[](const Row &a, const Row &b) { return a.code < b.code; });
	};
	sort(wubi_);
	sort(pinyin_);
	completion_weights_.clear();
	for (const auto &row : pinyin_)
		completion_weights_[row.text] =
			std::max(completion_weights_[row.text], row.weight);
	reverse_.clear();
	for (const auto &row : wubi_) {
		auto found = reverse_.find(row.text);
		if (found == reverse_.end() || better_reverse(row.code, found->second))
			reverse_[row.text] = row.code;
	}
	report_.merged_entries = wubi_.size();
	report_.added_phrases = report_.added.size();
	report_.skipped_phrases = report_.skipped.size();
	if (merge_pinyin)
		for (const auto &item : original_first) {
			if (item.first.size() != 4)
				continue;
			auto candidates = lookup(Mode::Wubi, item.first);
			if (!candidates.empty() && candidates[0].text != item.second.text)
				report_.changes.push_back({item.first, item.second.text,
										   candidates[0].text,
										   frequencies[item.second.text],
										   frequencies[candidates[0].text]});
		}
	report_.changed_first_candidates = report_.changes.size();
	std::stable_sort(
		report_.added.begin(), report_.added.end(),
		[](const auto &a, const auto &b) { return a.frequency > b.frequency; });
}
std::vector<Candidate> Dictionary::lookup(Mode mode,
										  const std::string &input) const {
	if (mode == Mode::English)
		return {};
	bool pinyin = mode == Mode::Pinyin;
	auto code = normalize(input, pinyin);
	if (code.empty() || (!pinyin && code.size() > 4))
		return {};
	const auto &rows = pinyin ? pinyin_ : wubi_;
	auto first = std::lower_bound(rows.begin(), rows.end(), code,
								  [](const Row &row, const std::string &value) {
									  return row.code < value;
								  });
	bool separated = pinyin && input.find('\'') != std::string::npos;
	auto query = separated ? input : code;
	auto key = [&](const Row *row) -> const std::string & {
		return separated ? row->spelling : row->code;
	};
	struct Match {
		const Row *row;
		double weight;
	};
	std::vector<Match> matches;
	for (auto it = first;
		 it != rows.end() && it->code.compare(0, code.size(), code) == 0;
		 ++it) {
		if (separated && it->spelling.compare(0, query.size(), query) != 0)
			continue;
		double weight = it->weight;
		if (!pinyin && merged_ && (key(&*it) != query || code.size() == 4)) {
			auto found = completion_weights_.find(it->text);
			weight = found == completion_weights_.end() ? 0.0 : found->second;
		}
		matches.push_back({&*it, weight});
	}
	std::stable_sort(matches.begin(), matches.end(),
					 [&](const Match &left, const Match &right) {
						 const auto *a = left.row, *b = right.row;
						 bool ae = key(a) == query, be = key(b) == query;
						 if (ae != be)
							 return ae;
						 if (left.weight != right.weight)
							 return left.weight > right.weight;
						 if (ae && !pinyin && merged_ && code.size() == 4 &&
							 a->weight != b->weight)
							 return a->weight > b->weight;
						 if (!ae && key(a).size() != key(b).size())
							 return key(a).size() < key(b).size();
						 if (!ae && key(a) != key(b))
							 return key(a) < key(b);
						 return a->order < b->order;
					 });
	std::vector<Candidate> result;
	std::set<std::u16string> seen;
	for (const auto &match : matches) {
		const auto *row = match.row;
		if (!seen.insert(row->text).second)
			continue;
		std::string hint = row->code.substr(code.size());
		if (pinyin) {
			auto found = reverse_.find(row->text);
			hint = found == reverse_.end() ? "" : found->second;
		}
		result.push_back({row->text, std::move(hint), key(row) == query});
	}
	return result;
}
} // namespace taosu
