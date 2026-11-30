#include "query_worker.h"
namespace taosu {
QueryWorker::QueryWorker() : worker_([this] { run(); }) {}
QueryWorker::~QueryWorker() {
	{
		std::lock_guard<std::mutex> lock(mutex_);
		stopped_ = true;
		if (running_)
			running_->store(true);
		pending_.reset();
	}
	changed_.notify_one();
	worker_.join();
}
void QueryWorker::submit(uint64_t token,
						 std::function<QueryReply(Cancellation)> work) {
	{
		std::lock_guard<std::mutex> lock(mutex_);
		if (running_)
			running_->store(true);
		pending_ = Work{token, std::move(work),
						std::make_shared<std::atomic_bool>(false)};
	}
	changed_.notify_one();
}
void QueryWorker::cancel() {
	std::lock_guard<std::mutex> lock(mutex_);
	if (running_)
		running_->store(true);
	pending_.reset();
	replies_.clear();
}
std::vector<QueryReply> QueryWorker::poll() {
	std::lock_guard<std::mutex> lock(mutex_);
	std::vector<QueryReply> result;
	while (!replies_.empty()) {
		result.push_back(std::move(replies_.front()));
		replies_.pop_front();
	}
	return result;
}
void QueryWorker::run() {
	for (;;) {
		Work work;
		{
			std::unique_lock<std::mutex> lock(mutex_);
			changed_.wait(lock,
						  [&] { return stopped_ || pending_.has_value(); });
			if (stopped_)
				return;
			work = std::move(*pending_);
			pending_.reset();
			running_ = work.cancellation;
		}
		QueryReply reply;
		try {
			reply = work.run(work.cancellation);
		} catch (const std::exception &e) {
			reply.error = e.what();
		} catch (...) {
			reply.error = "未知查询错误";
		}
		reply.token = work.token;
		{
			std::lock_guard<std::mutex> lock(mutex_);
			running_.reset();
			if (stopped_)
				return;
			if (work.cancellation->load())
				continue;
			replies_.clear();
			replies_.push_back(std::move(reply));
		}
	}
}
} // namespace taosu
