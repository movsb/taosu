#include "session.h"
#include "text.h"
#include <iostream>
#include <thread>
int cli_main(int argc, char **argv) {
	if (argc != 4 && argc != 5) {
		std::cerr
			<< "Usage: taosu_cli WUBI PINYIN USER_DIRECTORY [QUERY_HELPER]\n";
		return 2;
	}
	try {
		taosu::Session session(std::filesystem::u8path(argv[1]),
							   std::filesystem::u8path(argv[2]),
							   std::filesystem::u8path(argv[3]));
		if (argc == 5)
			session.set_query_service(std::make_shared<taosu::QueryService>(
				std::filesystem::absolute(std::filesystem::u8path(argv[4])),
				std::filesystem::absolute(std::filesystem::u8path(argv[1]))
					.parent_path(),
				std::filesystem::u8path(argv[3])));
		std::string line;
		// Commands represent solitary keys. Other lines are text key sequences.
		while (std::getline(std::cin, line)) {
			std::vector<taosu::Event> events;
			const std::pair<const char *, taosu::Key> commands[] = {
				{":space", taosu::Key::Space},
				{":enter", taosu::Key::Enter},
				{":escape", taosu::Key::Escape},
				{":backspace", taosu::Key::Backspace},
				{":up", taosu::Key::Up},
				{":down", taosu::Key::Down},
				{":left-shift", taosu::Key::LeftShift},
				{":right-shift", taosu::Key::RightShift}};
			bool command = false;
			for (const auto &entry : commands)
				if (line == entry.first) {
					events.push_back({entry.second});
					command = true;
					break;
				}
			if (!command)
				for (char c : line)
					events.push_back({taosu::Key::Text, c});
			for (const auto &event : events) {
				auto result = session.handle(event);
				if (!result.commit.empty())
					std::cout << "commit: " << taosu::to_utf8(result.commit)
							  << '\n';
				if (result.beep)
					std::cout << "beep\n";
			}
			while (session.query_pending() || session.reload_pending()) {
				session.poll_queries();
				session.poll_reload();
				std::this_thread::sleep_for(std::chrono::milliseconds(5));
			}
			if (!session.notice().empty())
				std::cout << "notice: " << session.notice() << '\n';
			if (session.phase() != taosu::Session::Phase::Normal)
				std::cout << "phrase: " << taosu::to_utf8(session.phrase())
						  << '\n';
			if ((session.phase() == taosu::Session::Phase::ChoosingReading ||
				 session.phase() == taosu::Session::Phase::ExternalReading)) {
				size_t start = session.reading_selected() / 5 * 5;
				for (size_t i = start;
					 i < session.reading_count() && i < start + 5; ++i)
					std::cout << (i - start + 1) << ": "
							  << session.reading_at(i) << '\n';
			}
			if (session.phase() == taosu::Session::Phase::UnicodeSearch) {
				std::cout << "query: u?" << session.unicode_query() << '\n';
				size_t start = session.choice_selected() / 5 * 5;
				const auto &values = session.unicode_candidates();
				for (size_t i = start; i < values.size() && i < start + 5; ++i)
					std::cout << taosu::to_utf8(values[i].text) << " "
							  << values[i].codepoints << " " << values[i].name
							  << '\n';
			}
			if (session.phase() == taosu::Session::Phase::ExternalWords) {
				size_t start = session.choice_selected() / 5 * 5;
				const auto &values = session.external_words();
				for (size_t i = start; i < values.size() && i < start + 5; ++i)
					std::cout << i - start + 1 << ": "
							  << taosu::to_utf8(values[i]) << '\n';
			}
			const auto &engine = session.engine();
			std::cout << "code: " << engine.composition() << '\n';
			for (size_t i = engine.page_start();
				 i < engine.candidates().size() && i < engine.page_start() + 5;
				 ++i)
				std::cout << (i - engine.page_start() + 1) << ": "
						  << taosu::to_utf8(engine.candidates()[i].text) << " "
						  << engine.candidates()[i].remaining_code << '\n';
			session.save_if_due();
		}
		return 0;
	} catch (const std::exception &error) {
		std::cerr << error.what() << '\n';
		return 1;
	}
}

#ifdef _WIN32
int wmain(int argc, wchar_t **argv) {
	std::vector<std::string> arguments;
	for (int i = 0; i < argc; ++i) {
		std::wstring wide = argv[i];
		arguments.push_back(
			taosu::to_utf8(std::u16string(wide.begin(), wide.end())));
	}
	std::vector<char *> pointers;
	for (auto &argument : arguments)
		pointers.push_back(argument.data());
	return cli_main(argc, pointers.data());
}
#else
int main(int argc, char **argv) { return cli_main(argc, argv); }
#endif
