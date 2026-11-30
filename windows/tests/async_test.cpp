#include "file_io.h"
#include "key_tracker.h"
#include "session.h"
#include <atomic>
#include <cstdlib>
#include <fstream>
#include <iostream>
#include <thread>
using namespace taosu;
#define CHECK(x)                                                               \
	do {                                                                       \
		if (!(x)) {                                                            \
			std::cerr << "check failed at " << __LINE__ << ": " << #x << '\n'; \
			std::exit(1);                                                      \
		}                                                                      \
	} while (false)
int main() {
	KeyTracker tracker;
	using M = KeyTracker::Modifier;
	tracker.modifier_down(M::LeftShift);
	CHECK(tracker.modifier_up(M::LeftShift)->key == Key::LeftShift);
	tracker.modifier_down(M::RightShift);
	tracker.key_down({Key::Text, 'A'});
	CHECK(!tracker.modifier_up(M::RightShift));
	tracker.modifier_down(M::Other);
	tracker.modifier_down(M::LeftShift);
	CHECK(!tracker.modifier_up(M::LeftShift));
	tracker.modifier_up(M::Other);
	tracker.modifier_down(M::RightShift);
	tracker.reset();
	CHECK(!tracker.modifier_up(M::RightShift));
	auto dir =
		std::filesystem::temp_directory_path() /
		("taosu-async-" +
		 std::to_string(UserData::Clock::now().time_since_epoch().count()));
	std::filesystem::create_directories(dir);
	{
		std::ofstream f(dir / "wubi.txt");
		f << "甲\taaaa\n乙\taaaa\n你\twq\n好\tvb\n";
	}
	{
		std::ofstream f(dir / "pinyin.txt");
		f << "甲\tjia\n乙\tyi\n你\tni\n好\thao\n";
	}
	Session first(dir / "wubi.txt", dir / "pinyin.txt", dir),
		second(dir / "wubi.txt", dir / "pinyin.txt", dir);
	auto type = [](Session &s, const std::string &text) {
		for (char c : text)
			s.handle({Key::Text, c});
	};
	auto wait = [](Session &s) {
		auto until = UserData::Clock::now() + std::chrono::seconds(5);
		while ((s.query_pending() || s.reload_pending()) &&
			   UserData::Clock::now() < until) {
			s.poll_queries();
			s.poll_reload();
			std::this_thread::sleep_for(std::chrono::milliseconds(1));
		}
		CHECK(!s.query_pending() && !s.reload_pending());
	};
	type(first, "aaaa2");
	type(second, "aaaa");
	CHECK(second.view().rows[0].text == u"乙");
	second.deactivate();
	first.add_phrase(u"你好", "ni hao");
	wait(first);
	type(second, "wqvb");
	wait(second);
	CHECK(second.view().rows[0].text == u"你好");
	second.deactivate();
	std::atomic<bool> started{false}, release{false};
	first.set_query_service(std::make_shared<QueryService>(
		"unused", "unused", dir, [&](const auto &, const auto &) {
			started = true;
			while (!release)
				std::this_thread::yield();
			return std::string(
				R"([{"text":"⌘","codePoints":["U+2318"],"name":"command"}])");
		}));
	type(first, "u?old");
	auto until = UserData::Clock::now() + std::chrono::seconds(5);
	while (!started && UserData::Clock::now() < until)
		std::this_thread::yield();
	CHECK(started);
	first.handle({Key::Escape});
	type(first, "wq");
	release = true;
	std::this_thread::sleep_for(std::chrono::milliseconds(10));
	first.poll_queries();
	CHECK(first.phase() == Session::Phase::Normal &&
		  first.view().composition == u"wq");
	CHECK(first.handle({Key::Space}).commit == u"你");
	first.delete_phrase(u"你");
	CHECK(first.view().rows.empty());
	wait(first);
	type(second, "wq");
	wait(second);
	for (const auto &row : second.view().rows)
		CHECK(row.text != u"你");

	// Model edits from another application/editor, bypassing the in-process
	// revision counter.
	auto check_time = UserData::Clock::now() + std::chrono::seconds(2);
	atomic_write(dir / "excluded.txt", "");
	CHECK(second.poll_user_files(check_time));
	wait(second);
	CHECK(second.engine().composition() == "wq");
	auto restored = second.view();
	CHECK(std::any_of(restored.rows.begin(), restored.rows.end(),
					  [](const auto &row) { return row.text == u"你"; }));
	atomic_write(dir / "manual.txt", "你好\tni hao\n好好\thao hao\n");
	CHECK(second.poll_user_files(check_time + std::chrono::seconds(2)));
	wait(second);
	CHECK(second.engine().composition() == "wq");
	second.deactivate();
	type(second, "vbvb");
	CHECK(second.engine().candidates()[0].text == u"好好");
	std::filesystem::remove(dir / "excluded.txt");
	std::filesystem::create_directory(dir / "excluded.txt");
	CHECK(second.poll_user_files(check_time + std::chrono::seconds(4)));
	wait(second);
	CHECK(second.engine().composition() == "vbvb" &&
		  second.engine().candidates()[0].text == u"好好");
	CHECK(!second.notice().empty());
	std::filesystem::remove_all(dir);
}
