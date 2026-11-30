#pragma once
#include "input_engine.h"
#include <atomic>
#include <chrono>
#include <filesystem>
#include <map>
#include <memory>
namespace taosu {
using Cancellation = std::shared_ptr<std::atomic_bool>;
struct UnicodeCandidate {
	std::u16string text;
	std::string codepoints, name;
};
struct ExternalResult {
	std::vector<std::u16string> words;
	std::map<std::u16string, std::vector<std::string>> readings;
};
// Runner takes argv directly; implementations must not send arguments through a
// shell.
using ProcessRunner = std::function<std::string(
	const std::filesystem::path &, const std::vector<std::string> &)>;
std::string run_query_process(const std::filesystem::path &executable,
							  const std::vector<std::string> &args);
std::string run_query_process_for(const std::filesystem::path &executable,
								  const std::vector<std::string> &args,
								  std::chrono::milliseconds timeout,
								  Cancellation cancellation = {});
class QueryService {
  public:
	QueryService(std::filesystem::path executable,
				 std::filesystem::path resources, std::filesystem::path user,
				 ProcessRunner runner = {})
		: executable_(std::move(executable)), resources_(std::move(resources)),
		  user_(std::move(user)), runner_(std::move(runner)) {}
	std::vector<UnicodeCandidate> unicode(const std::string &query,
										  Cancellation cancellation = {}) const;
	ExternalResult external(Mode mode, const std::string &code,
							Cancellation cancellation = {}) const;

  private:
	std::filesystem::path executable_, resources_, user_;
	ProcessRunner runner_;
	std::string run(const std::vector<std::string> &args,
					Cancellation cancellation) const;
};
} // namespace taosu
