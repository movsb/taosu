#pragma once
#include "query_service.h"
#include <condition_variable>
#include <deque>
#include <mutex>
#include <optional>
#include <thread>
#include <variant>
namespace taosu {
struct QueryReply {
	uint64_t token = 0;
	std::variant<std::vector<UnicodeCandidate>, ExternalResult> value;
	std::string error;
};
// Worker owns no Session or UI pointers. New pending work supersedes older
// queued work.
class QueryWorker {
  public:
	QueryWorker();
	~QueryWorker();
	QueryWorker(const QueryWorker &) = delete;
	QueryWorker &operator=(const QueryWorker &) = delete;
	void submit(uint64_t token, std::function<QueryReply(Cancellation)> work);
	std::vector<QueryReply> poll();
	void cancel();

  private:
	struct Work {
		uint64_t token;
		std::function<QueryReply(Cancellation)> run;
		Cancellation cancellation;
	};
	std::mutex mutex_;
	std::condition_variable changed_;
	std::optional<Work> pending_;
	std::deque<QueryReply> replies_;
	bool stopped_ = false;
	Cancellation running_;
	std::thread worker_;
	void run();
};
} // namespace taosu
