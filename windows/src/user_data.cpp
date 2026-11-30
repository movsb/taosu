#include "user_data.h"
#include "file_io.h"
#include "file_lock.h"
#include "text.h"
#include <fstream>
#include <limits>
#include <sstream>
#include <stdexcept>
namespace taosu {
namespace {
void lines(const std::filesystem::path &path,
		   const std::function<void(const std::string &, const std::string &)>
			   &consume) {
	if (std::filesystem::exists(path) &&
		!std::filesystem::is_regular_file(path))
		throw std::runtime_error("用户词库路径不是普通文件");
	std::ifstream input(path, std::ios::binary);
	if (!input) {
		if (!std::filesystem::exists(path))
			return;
		throw std::runtime_error("无法读取用户词库文件");
	}
	std::string line;
	bool first = true;
	while (std::getline(input, line)) {
		if (first && line.compare(0, 3, "\xef\xbb\xbf") == 0)
			line.erase(0, 3);
		first = false;
		if (!line.empty() && line.back() == '\r')
			line.pop_back();
		auto comment = line.find('#');
		if (comment != std::string::npos)
			line.erase(comment);
		auto first_nonspace = line.find_first_not_of(" \t");
		if (first_nonspace == std::string::npos)
			continue;
		line.erase(0, first_nonspace);
		auto last = line.find_last_not_of(" \t");
		line.erase(last + 1);
		auto tab = line.find('\t');
		consume(line.substr(0, tab),
				tab == std::string::npos ? "" : line.substr(tab + 1));
	}
	if (input.bad())
		throw std::runtime_error("读取用户词库失败");
}
} // namespace
UserData UserData::load(const std::filesystem::path &directory) {
	UserData data;
	data.directory_ = directory;
	lines(directory / "excluded.txt",
		  [&](const std::string &word, const std::string &code) {
			  auto text = from_utf8(word);
			  if (code.empty())
				  data.excluded_words_.insert(text);
			  else if (code.size() <= 4 &&
					   code.find_first_not_of("abcdefghijklmnopqrstuvwxyz") ==
						   std::string::npos)
				  data.excluded_codes_.insert({text, code});
		  });
	try {
		lines(directory / "manual.txt",
			  [&](const std::string &word, const std::string &reading) {
				  if (reading.empty())
					  throw std::invalid_argument("缺少拼音");
				  std::string normalized;
				  bool separator = false;
				  for (char c : reading) {
					  if (c == ' ' || c == '\'') {
						  separator = true;
						  continue;
					  }
					  if (c >= 'A' && c <= 'Z')
						  c += 32;
					  if (c < 'a' || c > 'z')
						  throw std::invalid_argument("无效拼音");
					  if (separator && !normalized.empty())
						  normalized += ' ';
					  separator = false;
					  normalized += c;
				  }
				  if (normalized.empty())
					  throw std::invalid_argument("缺少拼音");
				  data.manual_[from_utf8(word)] = normalized;
			  });
	} catch (const std::exception &error) {
		data.manual_.clear();
		data.issues_.push_back("跳过 manual.txt：" + std::string(error.what()));
	}
	lines(directory / "frequencies.txt", [&](const std::string &word,
											 const std::string &count) {
		if (count.empty() ||
			count.find_first_not_of("0123456789") != std::string::npos)
			return;
		try {
			auto number = std::stoull(count);
			auto text = from_utf8(word);
			if (number > 0)
				data.counts_[text] =
					std::max(data.counts_[text], static_cast<uint64_t>(number));
		} catch (const std::exception &) {
		}
	});
	return data;
}
namespace {
void append_record(const std::filesystem::path &path,
				   const std::string &record) {
	auto text = read_optional_file(path);
	if (!text.empty() && text.back() != '\n')
		text += '\n';
	atomic_write(path, text + record + "\n");
}
void validate_word(const std::u16string &word) {
	if (word.empty() || word.front() == u'#' ||
		word.find_first_of(u"\r\n\t") != std::u16string::npos)
		throw std::invalid_argument("无效词语");
}
} // namespace
void UserData::add_manual(const std::u16string &word,
						  const std::string &reading) {
	validate_word(word);
	if (reading.empty() ||
		reading.find_first_not_of("abcdefghijklmnopqrstuvwxyz '") !=
			std::string::npos ||
		reading.find_first_of("abcdefghijklmnopqrstuvwxyz") ==
			std::string::npos)
		throw std::invalid_argument("无效拼音");
	if (!is_hanzi(word))
		throw std::invalid_argument("请输入汉字词语");
	std::string normalized;
	size_t syllables = 0;
	bool separator = false;
	for (char c : reading) {
		if (c == ' ' || c == '\'') {
			separator = true;
			continue;
		}
		if (normalized.empty() || separator) {
			if (!normalized.empty())
				normalized += ' ';
			++syllables;
		}
		separator = false;
		normalized += c;
	}
	if (syllables != characters(word).size())
		throw std::invalid_argument("拼音音节数与汉字数不一致");
	FileLock lock(directory_ / "tmp/manual.lock");
	auto current = load(directory_);
	if (!current.issues_.empty())
		throw std::runtime_error(current.issues_.front());
	if (current.manual_.count(word))
		throw std::invalid_argument("词条已存在");

	append_record(directory_ / "manual.txt", to_utf8(word) + "\t" + normalized);
	manual_[word] = normalized;
	++revision_;
}
void UserData::exclude(const std::u16string &word, const std::string &code) {
	validate_word(word);
	if (code.size() > 4 ||
		code.find_first_not_of("abcdefghijklmnopqrstuvwxyz") !=
			std::string::npos)
		throw std::invalid_argument("无效五笔编码");

	FileLock lock(directory_ / "tmp/excluded.lock");
	if (load(directory_).excluded(word, code))
		return;
	append_record(directory_ / "excluded.txt",
				  to_utf8(word) + (code.empty() ? "" : "\t" + code));
	++revision_;
	if (code.empty())
		excluded_words_.insert(word);
	else
		excluded_codes_.insert({word, code});
}
void UserData::preserve_usage(const UserData &previous) {
	revision_ = previous.revision_;
	if (previous.dirty_) {
		pending_ = previous.pending_;
		for (const auto &item : pending_) {
			auto &count = counts_[item.first];
			count += std::min(item.second,
							  std::numeric_limits<uint64_t>::max() - count);
		}
		dirty_ = true;
		last_record_ = previous.last_record_;
	}
}
bool UserData::excluded(const std::u16string &word,
						const std::string &code) const {
	return excluded_words_.count(word) || excluded_codes_.count({word, code});
}
void UserData::record(const std::u16string &word, Clock::time_point now) {
	if (word.empty() || word.find_first_of(u"\r\n\t") != std::u16string::npos)
		return;
	auto &count = counts_[word];
	if (count != std::numeric_limits<uint64_t>::max())
		++count;
	auto &delta = pending_[word];
	if (delta != std::numeric_limits<uint64_t>::max())
		++delta;
	dirty_ = true;
	last_record_ = now;
}
bool UserData::save_due(Clock::time_point now) const {
	return dirty_ && now - last_record_ >= std::chrono::minutes(10);
}
void UserData::rank(std::vector<Candidate> &candidates, Mode mode,
					const std::string &code) const {
	if (mode != Mode::Pinyin && !(mode == Mode::Wubi && code.size() == 4))
		return;
	auto count = [&](const Candidate &c) {
		auto it = counts_.find(c.text);
		return it == counts_.end() ? uint64_t{0} : it->second;
	};
	std::stable_sort(candidates.begin(), candidates.end(),
					 [&](const Candidate &a, const Candidate &b) {
						 // Pinyin hints contain reverse Wubi codes, so
						 // exactness must be established by dictionary before
						 // ranking.
						 if (a.exact != b.exact)
							 return a.exact;
						 return count(a) > count(b);
					 });
}
void UserData::save() {
	// Re-read exclusions before saving. Failure leaves the existing frequency
	// file intact.
	FileLock lock(directory_ / "tmp/frequencies.lock");
	auto current = load(directory_);
	for (const auto &item : pending_) {
		auto &count = current.counts_[item.first];
		count +=
			std::min(item.second, std::numeric_limits<uint64_t>::max() - count);
	}
	std::ostringstream output;
	for (const auto &item : current.counts_)
		if (item.second && !current.excluded(item.first))
			output << to_utf8(item.first) << '\t' << item.second << '\n';
	atomic_write(directory_ / "frequencies.txt", output.str());
	counts_ = std::move(current.counts_);
	pending_.clear();
	dirty_ = false;
	// Invalidate dictionary reloads that captured an older frequency snapshot.
	++revision_;
}
} // namespace taosu
