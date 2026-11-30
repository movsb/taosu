#include "query_service.h"
#include "json.h"
#include "text.h"
#include <stdexcept>
namespace taosu {
std::string QueryService::run(const std::vector<std::string> &args,
							  Cancellation cancellation) const {
	if (cancellation && cancellation->load())
		throw std::runtime_error("查询已取消");
	auto output =
		runner_ ? runner_(executable_, args)
				: run_query_process_for(executable_, args,
										std::chrono::seconds(30), cancellation);
	if (cancellation && cancellation->load())
		throw std::runtime_error("查询已取消");
	return output;
}
std::vector<UnicodeCandidate>
QueryService::unicode(const std::string &query,
					  Cancellation cancellation) const {
	auto json = Json::parse(run({"unicode", query}, cancellation));
	std::vector<UnicodeCandidate> results;
	for (const auto &entry : json.array()) {
		const auto &object = entry.object();
		UnicodeCandidate candidate;
		candidate.text = from_utf8(object.at("text").string());
		candidate.name = object.at("name").string();
		for (const auto &point : object.at("codePoints").array()) {
			if (!candidate.codepoints.empty())
				candidate.codepoints += ' ';
			candidate.codepoints += point.string();
		}
		results.push_back(std::move(candidate));
	}
	return results;
}
ExternalResult QueryService::external(Mode mode, const std::string &code,
									  Cancellation cancellation) const {
	std::vector<std::string> args;
	if (mode == Mode::Pinyin)
		args.push_back("pinyin");
	args.insert(args.end(), {resources_.u8string(), user_.u8string(), code});
	auto json = Json::parse(run(args, cancellation));
	const auto &object = json.object();
	ExternalResult result;
	if (!std::holds_alternative<std::nullptr_t>(object.at("words").value))
		for (const auto &word : object.at("words").array())
			result.words.push_back(from_utf8(word.string()));
	if (!std::holds_alternative<std::nullptr_t>(object.at("readings").value))
		for (const auto &entry : object.at("readings").object())
			for (const auto &reading : entry.second.array())
				result.readings[from_utf8(entry.first)].push_back(
					reading.string());
	return result;
}
} // namespace taosu
