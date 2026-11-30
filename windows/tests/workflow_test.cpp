#include "json.h"
#include "session.h"
#include "settings.h"
#include "text.h"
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
	auto dir =
		std::filesystem::temp_directory_path() /
		("taosu-workflow-" +
		 std::to_string(UserData::Clock::now().time_since_epoch().count()));
	std::filesystem::create_directories(dir);
	{
		std::ofstream f(dir / "wubi.txt");
		f << "你\twq\n好\tvb\n重\ttg\n";
	}
	{
		std::ofstream f(dir / "pinyin.txt");
		f << "你\tni\n好\thao\n重\tzhong\n重\tchong\n";
	}
	{
		// A warm context shares the snapshot, while a changed source file must
		// create a new snapshot without mutating an already active context.
		auto cache_dir = dir / "cache-test";
		std::filesystem::create_directories(cache_dir);
		std::filesystem::copy_file(dir / "wubi.txt", cache_dir / "wubi.txt");
		std::filesystem::copy_file(dir / "pinyin.txt",
								   cache_dir / "pinyin.txt");
		Session first(cache_dir / "wubi.txt", cache_dir / "pinyin.txt",
					  cache_dir);
		Session warm(cache_dir / "wubi.txt", cache_dir / "pinyin.txt",
					 cache_dir);
		warm.handle({Key::Text, 'w'});
		warm.handle({Key::Text, 'q'});
		CHECK(warm.handle({Key::Space}).commit == u"你");
		{
			std::ofstream file(cache_dir / "wubi.txt", std::ios::app);
			file << "字\taa\n";
		}
		Session changed(cache_dir / "wubi.txt", cache_dir / "pinyin.txt",
						cache_dir);
		for (char c : std::string("aa")) {
			first.handle({Key::Text, c});
			changed.handle({Key::Text, c});
		}
		CHECK(first.engine().candidates().empty());
		CHECK(changed.handle({Key::Space}).commit == u"字");
	}
	Session s(dir / "wubi.txt", dir / "pinyin.txt", dir);
	auto wait = [&] {
		auto until = std::chrono::steady_clock::now() + std::chrono::seconds(5);
		while ((s.query_pending() || s.reload_pending()) &&
			   std::chrono::steady_clock::now() < until) {
			s.poll_queries();
			s.poll_reload();
			std::this_thread::sleep_for(std::chrono::milliseconds(1));
		}
		CHECK(!s.query_pending() && !s.reload_pending());
	};
	auto type = [&](const std::string &text) {
		for (char c : text)
			s.handle({Key::Text, c});
	};
	CHECK(s.wants_event({Key::Text, 'a'}));
	CHECK(!s.wants_event({Key::Text, '3'}));
	CHECK(!s.wants_event({Key::Other}));
	CHECK(!s.view().has_content());
	type("aaaa");
	CHECK(!s.view().composition.empty() && !s.view().has_content());
	s.handle({Key::Escape});
	type("zm");
	CHECK(s.view().editing_phrase && s.view().shows_header() &&
		  s.view().has_content());
	CHECK(s.view().phrase.empty() && s.view().rows.empty());
	CHECK(s.phase() == Session::Phase::EditingPhrase);
	CHECK(s.document_composition().empty());
	CHECK(!s.view().deletion_allowed);
	type("wq");
	CHECK(s.handle({Key::Space}).commit.empty());
	CHECK(s.phrase() == u"你");
	type("vb");
	s.handle({Key::Enter});
	CHECK(s.phrase() == u"你好");
	s.handle({Key::Enter});
	CHECK(s.phase() == Session::Phase::ChoosingReading);
	CHECK(s.reading_count() == 1 && s.reading_at(0) == "ni hao");
	CHECK(s.handle({Key::RightShift}).commit.empty());
	CHECK(s.phase() == Session::Phase::EditingPhrase && s.phrase() == u"你好");
	CHECK(s.engine().mode() == Mode::Pinyin &&
		  s.document_composition().empty());
	s.handle({Key::RightShift});
	CHECK(s.phrase() == u"你好" && s.engine().mode() == Mode::Wubi);
	s.handle({Key::Enter});
	CHECK(s.phase() == Session::Phase::ChoosingReading);

	CHECK(s.handle({Key::Space}).commit.empty());
	CHECK(s.notice() == "已添加");
	wait();
	type("wqvb");
	CHECK(s.view().deletion_allowed);
	CHECK(s.handle({Key::Space}).commit == u"你好");
	type("zmwq");
	s.handle({Key::Space});
	type("vb");
	s.handle({Key::Space});
	CHECK(s.handle({Key::Enter}).beep);
	CHECK(s.notice() == "词条已存在");
	s.deactivate();
	auto service = std::make_shared<QueryService>(
		"unused", "unused", dir,
		[](const auto &, const std::vector<std::string> &args) {
			if (args[0] == "unicode")
				return std::string(
					R"([{"text":"😀","codePoints":["U+1F600"],"name":"grinning face"}])");
			return std::string(
				R"({"words":["你好","你重","好重"],"readings":{"你":["ni"],"重":["chong","zhong"]}})");
		});
	s.set_query_service(service);
	type("u?face");
	wait();
	CHECK(s.phase() == Session::Phase::UnicodeSearch);
	CHECK(s.unicode_candidates().size() == 1);
	CHECK(s.handle({Key::Enter}).commit == u"😀");
	type("wq*");
	wait();
	CHECK(s.phase() == Session::Phase::ExternalWords);
	CHECK(s.external_words().size() == 2);
	s.handle({Key::Space});
	CHECK(s.phase() == Session::Phase::ExternalReading);
	CHECK(s.reading_count() == 2);
	CHECK(s.handle({Key::Space}).commit == u"你重");
	wait();
	CHECK(s.phase() == Session::Phase::Normal);
	type("vb*");
	wait();
	CHECK(s.deactivate().commit == u"vb");
	type("vb*");
	wait();
	CHECK(s.handle({Key::Text, 'c', true}).commit == u"vb");
	type("vb*");
	wait();
	s.handle({Key::Escape});
	CHECK(s.engine().composition() == "vb");
	s.deactivate();
	{
		std::ofstream f(dir / "settings.json");
		f << R"({"mergePinyinIntoWubi":false,"future":{"list":[1,true,null,"\uD83D\uDE00"]}})";
	}
	CHECK(!Settings::load(dir / "settings.json").merge_pinyin_into_wubi);
	s.reload();
	type("wqvb");
	CHECK(s.engine().candidates().empty());
	s.deactivate();
	{
		std::ofstream f(dir / "settings.json");
		f << R"({"mergePinyinIntoWubi":"false"})";
	}
	s.reload();
	CHECK(s.notice().find("设置文件无效") != std::string::npos);
	bool failed = false;
	type("wq");
	CHECK(s.handle({Key::Space}).commit == u"你");
	for (const auto &invalid :
		 {"{", "[]x", "01", "{\"a\":1,\"a\":2}", "\"\\uD800\""}) {
		failed = false;
		try {
			Json::parse(invalid);
		} catch (...) {
			failed = true;
		}
		CHECK(failed);
	}
	CHECK(from_utf8(to_utf8(u"字😀")) == u"字😀");
	failed = false;
	try {
		from_utf8(std::string("\xc0\x80", 2));
	} catch (...) {
		failed = true;
	}
	CHECK(failed);
	ManualReadings many(u"重重重重重重重重重重", [](const auto &) {
		return std::vector<std::string>{"zhong", "chong"};
	});
	CHECK(many.size() == 1024 &&
		  many.at(1023) ==
			  "chong chong chong chong chong chong chong chong chong chong");
	{
		std::ofstream f(dir / "manual.txt");
		f << "bad record\n";
	}
	{
		std::ofstream f(dir / "settings.json");
		f << R"({"mergePinyinIntoWubi":null})";
	}
	CHECK(Settings::load(dir / "settings.json").merge_pinyin_into_wubi);
	s.reload();
	CHECK(s.notice().find("manual.txt") != std::string::npos);
	type("wq");
	CHECK(s.handle({Key::Space}).commit == u"你");
	std::filesystem::create_directory(dir / "excluded.txt");
	failed = false;
	try {
		s.reload();
	} catch (...) {
		failed = true;
	}
	CHECK(failed);
	type("wq");
	CHECK(s.handle({Key::Space}).commit == u"你");
	std::filesystem::remove_all(dir);
}
