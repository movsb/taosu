#include "remote_session.h"
#include "text.h"
#include <iostream>
#include <thread>
int cli_main(int argc, char **argv) {
	if (argc != 3) {
		std::cerr << "Usage: taosu_cli INSTALLATION_DIRECTORY USER_DIRECTORY\n";
		return 2;
	}
	try {
		taosu::RemoteSession session(std::filesystem::absolute(std::filesystem::u8path(argv[1])), std::filesystem::absolute(std::filesystem::u8path(argv[2])));
		std::string line;
		while (std::getline(std::cin, line)) {
			std::vector<taosu::Event> events;
			const std::pair<const char *, taosu::Key> commands[] = {
				{":space", taosu::Key::Space}, {":enter", taosu::Key::Enter}, {":escape", taosu::Key::Escape},
				{":backspace", taosu::Key::Backspace}, {":up", taosu::Key::Up}, {":down", taosu::Key::Down},
				{":left-shift", taosu::Key::LeftShift}, {":right-shift", taosu::Key::RightShift}
			};
			bool command = false;
			for (const auto &entry : commands) if (line == entry.first) { events.push_back({entry.second}); command = true; break; }
			if (!command) for (char c : line) events.push_back(c == ' ' ? taosu::Event{taosu::Key::Space} : taosu::Event{taosu::Key::Text, c});
			for (const auto &event : events) {
				auto result = session.handle(event);
				if (!result.commit.empty()) std::cout << "commit: " << taosu::to_utf8(result.commit) << '\n';
				if (result.beep) std::cout << "beep\n";
			}
			auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(35);
			while (session.view().busy) {
				if (std::chrono::steady_clock::now() >= deadline) throw std::runtime_error("后台查询超时");
				session.poll(); std::this_thread::sleep_for(std::chrono::milliseconds(5));
			}
			const auto &view = session.view();
			if (!view.notice.empty()) std::cout << "notice: " << view.notice << '\n';
			if (view.editing_phrase) std::cout << "phrase: " << taosu::to_utf8(view.phrase) << '\n';
			std::cout << "code: " << taosu::to_utf8(view.composition) << '\n';
			for (size_t i = 0; i < view.rows.size(); ++i) std::cout << i + 1 << ": " << taosu::to_utf8(view.rows[i].text) << " " << view.rows[i].hint << '\n';
		}
		return 0;
	} catch (const std::exception &error) { std::cerr << error.what() << '\n'; return 1; }
}
#ifdef _WIN32
int wmain(int argc, wchar_t **argv) {
	std::vector<std::string> arguments;
	std::vector<char *> pointers;
	for (int i = 0; i < argc; ++i) arguments.push_back(taosu::to_utf8(std::u16string(reinterpret_cast<const char16_t *>(argv[i]))));
	for (auto &argument : arguments) pointers.push_back(argument.data());
	return cli_main(argc, pointers.data());
}
#else
int main(int argc, char **argv) { return cli_main(argc, argv); }
#endif
