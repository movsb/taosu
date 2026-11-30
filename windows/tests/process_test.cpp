#include "json.h"
#include "query_service.h"
#include "query_worker.h"
#include <cstdlib>
#include <iostream>
#include <thread>
using namespace taosu;
#define CHECK(x)                                                               \
	do {                                                                       \
		if (!(x)) {                                                            \
			std::cerr << "process check failed at " << __LINE__ << '\n';       \
			std::exit(1);                                                      \
		}                                                                      \
	} while (false)
int main(int argc, char **argv) {
	if (argc > 1) {
		std::string command = argv[1];
		if (command == "--echo") {
			std::cout << json_string(argv[2]);
			return 0;
		}
		if (command == "--large") {
			std::cout << std::string(1024 * 1024, 'x');
			return 0;
		}
		if (command == "--fail") {
			std::cerr << "expected diagnostic";
			return 7;
		}
		if (command == "--wait") {
			std::this_thread::sleep_for(std::chrono::seconds(5));
			return 0;
		}
		return 2;
	}
	auto executable = std::filesystem::absolute(argv[0]);
	std::string argument = " spaces \\\" $() `echo nope` & | ";
	auto output = run_query_process(executable, {"--echo", argument});
	CHECK(Json::parse(output).string() == argument);
	CHECK(run_query_process(executable, {"--large"}).size() == 1024 * 1024);
	bool failed = false;
	try {
		run_query_process(executable, {"--fail"});
	} catch (const std::exception &e) {
		failed = std::string(e.what()).find("expected diagnostic") !=
				 std::string::npos;
	}
	CHECK(failed);
	failed = false;
	auto started = std::chrono::steady_clock::now();
	try {
		run_query_process_for(executable, {"--wait"},
							  std::chrono::milliseconds(100));
	} catch (const std::exception &e) {
		failed = std::string(e.what()).find("超时") != std::string::npos;
	}
	CHECK(failed &&
		  std::chrono::steady_clock::now() - started < std::chrono::seconds(3));
	failed = false;
	try {
		run_query_process(executable.parent_path() / "nonexistent-taosu-helper",
						  {});
	} catch (...) {
		failed = true;
	}
	CHECK(failed);

	auto cancellation = std::make_shared<std::atomic_bool>(false);
	std::thread cancel([cancellation] {
		std::this_thread::sleep_for(std::chrono::milliseconds(100));
		cancellation->store(true);
	});
	started = std::chrono::steady_clock::now();
	failed = false;
	try {
		run_query_process_for(executable, {"--wait"}, std::chrono::seconds(30),
							  cancellation);
	} catch (const std::exception &e) {
		failed = std::string(e.what()).find("取消") != std::string::npos;
	}
	cancel.join();
	CHECK(failed &&
		  std::chrono::steady_clock::now() - started < std::chrono::seconds(3));
	std::atomic_bool running{false};
	QueryWorker worker;
	worker.submit(1, [&](Cancellation token) {
		running = true;
		run_query_process_for(executable, {"--wait"}, std::chrono::seconds(30),
							  token);
		return QueryReply{};
	});
	auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(3);
	while (!running && std::chrono::steady_clock::now() < deadline)
		std::this_thread::yield();
	CHECK(running);
	worker.submit(2, [](Cancellation) { return QueryReply{}; });
	std::vector<QueryReply> replies;
	while (replies.empty() && std::chrono::steady_clock::now() < deadline) {
		replies = worker.poll();
		std::this_thread::sleep_for(std::chrono::milliseconds(1));
	}
	CHECK(replies.size() == 1 && replies[0].token == 2 &&
		  replies[0].error.empty());

	running = false;
	auto closing = std::make_unique<QueryWorker>();
	closing->submit(3, [&](Cancellation token) {
		running = true;
		run_query_process_for(executable, {"--wait"}, std::chrono::seconds(30),
							  token);
		return QueryReply{};
	});
	deadline = std::chrono::steady_clock::now() + std::chrono::seconds(3);
	while (!running && std::chrono::steady_clock::now() < deadline)
		std::this_thread::yield();
	CHECK(running);
	started = std::chrono::steady_clock::now();
	closing.reset();
	CHECK(std::chrono::steady_clock::now() - started < std::chrono::seconds(3));
}
