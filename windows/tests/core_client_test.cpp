#include "core_client.h"
#include "remote_session.h"
#include "file_io.h"
#include "key_tracker.h"
#include "text.h"
#include <chrono>
#include <iostream>
#include <thread>
using namespace taosu;
#define CHECK(condition) do { if (!(condition)) throw std::runtime_error("C++ core client check failed at line " + std::to_string(__LINE__)); } while (false)
static Result type(RemoteSession &s, const std::string &text) {
	Result r;
	for (char c : text) r = s.handle(c == ' ' ? Event{Key::Space} : Event{Key::Text, c});
	return r;
}
static void await(RemoteSession &s) {
	auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(10);
	while (s.view().busy) {
		CHECK(std::chrono::steady_clock::now() < deadline);
		s.poll(); std::this_thread::sleep_for(std::chrono::milliseconds(5));
	}
}
int client_main(int argc, char **argv) {
	try {
		if (argc == 4 && std::string(argv[1]) == "--mismatch") {
			RemoteSession session(std::filesystem::u8path(argv[2]), std::filesystem::u8path(argv[3]));
			CHECK(session.view().notice == restart_application_notice);
			CHECK(session.needs_cleanup() && session.document_composition().empty());
			CHECK(!session.wants_event({Key::Text, 'w'}));
			auto result = session.handle({Key::Text, 'w'});
			CHECK(!result.handled && result.commit.empty() && result.hint == restart_application_notice);
			std::cout << "PASS: incompatible core prompts application restart without launching or retrying an old core\n";
			return 0;
		}
		if (argc == 3 && std::string(argv[1]) == "--shutdown") {
			CoreClient client(CoreEndpoint::parse(read_optional_file(std::filesystem::u8path(argv[2]))));
			CoreRequest request; request.operation = CoreOperation::Shutdown; client.call(request); return 0;
		}
		CHECK(argc == 2 || (argc == 4 && std::string(argv[1]) == "--launch"));
		std::filesystem::path endpoint_path;
		if (argc == 4) {
			auto installation = std::filesystem::u8path(argv[2]), user = std::filesystem::u8path(argv[3]);
			RemoteSession bootstrap(installation, user);
			endpoint_path = user / "tmp/core.json";
		} else endpoint_path = std::filesystem::u8path(argv[1]);
		auto endpoint = CoreEndpoint::parse(read_optional_file(endpoint_path));
		RemoteSession first(endpoint), second(endpoint);
		CHECK(first.wants_event({Key::Text, 'w'}));
		CHECK(first.view().composition.empty());
		type(first, "wq");
		CHECK(first.view().composition == u"wq");
		CHECK(!first.view().rows.empty() && first.view().rows[0].text == u"你");
		CHECK(second.view().composition.empty());
		CHECK(first.wants_event({Key::Space}));
		CHECK(first.handle({Key::Space}).commit == u"你");
		type(first, "zd");
		CHECK(first.phase() == RemoteSession::Phase::DateTimeSelection && first.view().selecting_datetime);
		CHECK(first.view().rows.size() == 3 && first.document_composition().empty());
		type(first, "t"); CHECK(first.view().composition == u"zdt");
		auto date_time = first.view().rows[0].text;
		CHECK(first.handle({Key::Enter}).commit == date_time);
		type(first, "z=pow(2, 3)");
		CHECK(first.phase() == RemoteSession::Phase::Calculation && first.view().calculating);
		CHECK(first.view().shows_header() && first.view().composition == u"z= pow(2, 3)│");
		CHECK(first.document_composition().empty() && !first.view().deletion_allowed);
		CHECK(first.view().rows[0].text == u"8" && first.wants_event({Key::Left}));
		first.handle({Key::Left}); first.handle({Key::Backspace}); type(first, "4");
		CHECK(first.view().composition == u"z= pow(2, 4│)" && first.view().rows[0].text == u"16");
		CHECK(first.wants_event({Key::Text, '\x01', true}));
		first.handle({Key::Text, '\x01', true});
		CHECK(first.view().composition == u"z= │pow(2, 4)");
		first.handle({Key::Text, '\x05', true});
		CHECK(first.view().composition == u"z= pow(2, 4)│");
		first.handle({Key::Tab}); CHECK(first.handle({Key::Enter}).commit == u"0x10");
		type(second, "z=ans*2");
		CHECK(second.view().rows[0].text == u"32" && second.handle({Key::Enter}).commit == u"32");
		type(first, "z="); CHECK(first.view().rows.empty());
		first.handle({Key::Down}); CHECK(first.view().rows[0].text == u"ans*2");
		first.handle({Key::Down}); CHECK(first.handle({Key::Enter}).commit.empty());
		CHECK(first.view().composition == u"z= pow(2, 4)│" && first.view().rows[0].text == u"16");
		CHECK(first.handle({Key::Enter}).commit == u"16");
		type(first, "z=12+3");
		CHECK(first.wants_event({Key::Text, '\x02', true}) && first.wants_event({Key::Text, '\x06', true}));
		first.handle({Key::Text, '\x02', true}); CHECK(first.view().composition == u"z= 12+│3");
		first.handle({Key::Text, '\x06', true}); CHECK(first.view().composition == u"z= 12+3│");
		first.handle({Key::Left}); first.handle({Key::Left});
		CHECK(first.wants_event({Key::Text, '\x15', true}));
		first.handle({Key::Text, '\x15', true});
		CHECK(first.view().composition == u"z= │+3" && first.view().rows[0].text == u"3");
		first.handle({Key::Text, '\x05', true}); first.handle({Key::Text, '\x15', true});
		CHECK(first.view().composition == u"z= │" && first.phase() == RemoteSession::Phase::Calculation && first.view().rows.empty());
		first.handle({Key::Escape});
		type(first, "u+1F600"); CHECK(first.handle({Key::Enter}).commit == u"😀");
		type(first, "p?ni3hao3"); CHECK(first.handle({Key::Enter}).commit == u"nǐhǎo");
		first.restore_mode({Mode::English, Mode::Pinyin});
		CHECK(!first.wants_event({Key::Text, 'a'})); CHECK(!first.handle({Key::Text, 'a'}).handled);
		CHECK(first.handle({Key::LeftShift}).handled && first.view().mode == Mode::Pinyin);
		first.handle({Key::RightShift});
		type(first, ";"); CHECK(first.view().composition == u";" && first.mode_state().current == Mode::Wubi);
		first.deactivate();
		// The fixture has no existing phrase, so these keys exercise service-side saving.
		type(first, "zmwq vbg ");
		CHECK(first.phase() == RemoteSession::Phase::EditingPhrase && first.view().phrase == u"你好");
		CHECK(first.document_composition().empty());
		first.handle({Key::Enter});
		CHECK(first.phase() == RemoteSession::Phase::ChoosingReading && first.view().rows[0].text == u"ni hao");
		CHECK(first.handle({Key::Space}).commit.empty());
		await(first);
		CHECK(first.phase() == RemoteSession::Phase::Normal);
		type(first, "wvvb*"); await(first);
		CHECK(first.phase() == RemoteSession::Phase::ExternalWords);
		bool selected_external = false;
		for (size_t page = 0; page <= first.view().total / 5; ++page) {
			const auto &rows = first.view().rows;
			for (size_t i = 0; i < rows.size(); ++i) if (rows[i].text == u"你好好") {
				first.handle({Key::Text, static_cast<char>('1' + i)}); selected_external = true; break;
			}
			if (selected_external) break;
			first.handle({Key::Text, '.'});
		}
		CHECK(selected_external && first.view().rows[0].text == u"ni hao hao");
		CHECK(first.handle({Key::Space}).commit == u"你好好"); await(first);
		type(first, "u?command"); await(first);
		CHECK(!first.view().rows.empty());
		bool found = false;
		for (const auto &row : first.view().rows) if (row.text == u"⌘") found = true;
		CHECK(found); CHECK(first.handle({Key::Enter}).commit == u"⌘");
		first.delete_phrase(u"你", "abcde"); CHECK(!first.view().notice.empty());
		type(first, "wq"); CHECK(first.handle({Key::Space}).commit == u"你");
		first.delete_phrase(u"你", "wq"); type(first, "wq");
		for (const auto &row : first.view().rows) CHECK(row.text != u"你");
		first.discard(); await(first);
		KeyTracker tracker;
		tracker.modifier_down(KeyTracker::Modifier::RightShift);
		auto event = tracker.modifier_up(KeyTracker::Modifier::RightShift); CHECK(event);
		first.handle(*event); CHECK(first.view().mode == Mode::Pinyin);
		first.restore_mode({Mode::Wubi, Mode::Wubi});
		type(first, "w");
		CoreClient admin(endpoint);
		CoreRequest shutdown; shutdown.operation = CoreOperation::Shutdown; admin.call(shutdown);
		auto stopped = std::chrono::steady_clock::now() + std::chrono::seconds(2);
		while (!first.needs_cleanup() && std::chrono::steady_clock::now() < stopped) { first.poll(); std::this_thread::sleep_for(std::chrono::milliseconds(5)); }
		CHECK(first.document_composition().empty() && first.needs_cleanup());
		first.acknowledge_cleanup(); CHECK(!first.poll());
		std::cout << "PASS: C++ ↔ Go binary protocol, TSF probes, sessions, modes, phrase saving, external/Unicode queries and disconnect cleanup\n";
		return 0;
	} catch (const std::exception &error) { std::cerr << error.what() << '\n'; return 1; }
}

#ifdef _WIN32
int wmain(int argc, wchar_t **argv) {
	std::vector<std::string> arguments;
	std::vector<char *> pointers;
	for (int i = 0; i < argc; ++i) arguments.push_back(to_utf8(std::u16string(reinterpret_cast<const char16_t *>(argv[i]))));
	for (auto &argument : arguments) pointers.push_back(argument.data());
	return client_main(argc, pointers.data());
}
#else
int main(int argc, char **argv) { return client_main(argc, argv); }
#endif
