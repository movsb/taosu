#include "dictionary.h"
#include "file_io.h"
#include "file_lock.h"
#include "session.h"
#include "special_input.h"
#include "user_data.h"
#include <cstdlib>
#include <fstream>
#include <iostream>
#include <sstream>
#include <thread>
using namespace taosu;
void check(bool ok) {
	if (!ok) {
		std::cerr << "user/special check failed\n";
		std::exit(1);
	}
}
int main() {
	auto directory =
		std::filesystem::temp_directory_path() /
		("taosu-test-" +
		 std::to_string(UserData::Clock::now().time_since_epoch().count()));
	std::filesystem::create_directories(directory);
	{
		std::ofstream f(directory / "excluded.txt");
		f << "坏\n八\tw\n";
	}
	{
		std::ofstream f(directory / "frequencies.txt");
		f << "你\t2\n你\t5\n好\t3\n坏\t7\n";
	}
	{
		std::ofstream f(directory / "manual.txt");
		f << "你好\tni hao\n";
	}
	auto data = UserData::load(directory);
	std::istringstream w("你\twq\n好\tvb\n坏\tfgi\n"),
		p("你\tni\n好\thao\n坏\thuai\n");
	auto dictionary = Dictionary::read(w, p);
	dictionary.apply_user_data(data);
	check(dictionary.lookup(Mode::Wubi, "wqvb")[0].text == u"你好");
	check(dictionary.lookup(Mode::Pinyin, "nihao")[0].text == u"你好");
	check(dictionary.lookup(Mode::Pinyin, "huai").empty());

	check(data.excluded(u"坏") && data.excluded(u"八", "w") &&
		  !data.excluded(u"八", "wty"));
	std::vector<Candidate> candidates{
		{u"好", ""}, {u"你", ""}, {u"坏", "", false}};
	data.rank(candidates, Mode::Pinyin, "ni");
	check(candidates[0].text == u"你" && candidates[2].text == u"坏");
	auto now = UserData::Clock::now();
	data.record(u"你", now);
	check(!data.save_due(now + std::chrono::minutes(9)) &&
		  data.save_due(now + std::chrono::minutes(10)));
	data.save();
	check(!data.save_due(now + std::chrono::minutes(11)));
	std::ifstream saved(directory / "frequencies.txt");
	std::string text((std::istreambuf_iterator<char>(saved)), {});
	check(text.find("坏") == std::string::npos &&
		  text.find("你\t6") != std::string::npos);
	check(unicode_codepoint("1F600") == std::optional<std::u16string>(u"😀"));
	check(!unicode_codepoint("D800") && !unicode_codepoint("110000"));
	check(pinyin_tones("Ni3 hao3") == std::optional<std::u16string>(u"Nǐ hǎo"));
	check(pinyin_tones("nv3") == std::optional<std::u16string>(u"nǚ"));
	check(!pinyin_tones("ni") && !pinyin_tones(" ni3"));
	InputEngine engine(
		[](Mode, const std::string &) { return std::vector<Candidate>{}; });
	for (char c : std::string("u+1F600"))
		engine.handle({Key::Text, c});
	check(engine.handle({Key::Enter}).commit == u"😀");
	for (char c : std::string("p?ni3hao3"))
		engine.handle({Key::Text, c});
	check(engine.handle({Key::Enter}).commit == u"nǐhǎo");
	for (char c : std::string("u+D800"))
		engine.handle({Key::Text, c});
	check(engine.handle({Key::Enter}).beep && engine.composition() == "u+D800");
	data.add_manual(u"您好", "nin hao");
	check(UserData::load(directory).manual().count(u"您好"));
	bool duplicate = false;
	try {
		data.add_manual(u"您好", "nin hao");
	} catch (const std::invalid_argument &) {
		duplicate = true;
	}
	check(duplicate);
	{
		std::ofstream f(directory / "wubi.txt");
		f << "你\twq\n好\tvb\n";
	}
	{
		std::ofstream f(directory / "pinyin.txt");
		f << "你\tni\n好\thao\n";
	}
	Session session(directory / "wubi.txt", directory / "pinyin.txt",
					directory);
	session.engine().handle({Key::Text, 'w'});
	check(session.engine().handle({Key::Space}).commit == u"你");
	auto wait_reload = [&] {
		while (session.reload_pending()) {
			session.poll_reload();
			std::this_thread::sleep_for(std::chrono::milliseconds(1));
		}
	};
	session.add_phrase(u"好你", "hao ni");
	wait_reload();
	session.engine().handle({Key::Text, 'v'});
	session.delete_phrase(u"好");
	wait_reload();
	check(session.engine().composition() == "v");
	check(std::none_of(session.engine().candidates().begin(),
					   session.engine().candidates().end(),
					   [](const Candidate &c) { return c.text == u"好"; }));
	duplicate = false;
	try {
		session.add_phrase(u"你", "ni");
	} catch (const std::invalid_argument &) {
		duplicate = true;
	}
	check(duplicate);

	// Independent stores model different application processes reading the same
	// baseline.
	auto first_store = UserData::load(directory),
		 second_store = UserData::load(directory);
	first_store.record(u"共用");
	second_store.record(u"共用");
	first_store.save();
	second_store.save();
	auto content = read_optional_file(directory / "frequencies.txt");
	check(content.find("共用\t2") != std::string::npos);
	first_store.record(u"共用");
	{
		FileLock held(directory / "tmp/frequencies.lock");
		bool busy = false;
		try {
			first_store.save();
		} catch (...) {
			busy = true;
		}
		check(busy &&
			  read_optional_file(directory / "frequencies.txt") == content);
	}
	first_store.save();
	check(read_optional_file(directory / "frequencies.txt").find("共用\t3") !=
		  std::string::npos);
	std::filesystem::remove_all(directory);
}
