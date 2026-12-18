#include "remote_session.h"
#include "file_io.h"
#include "text.h"
#include <chrono>
#include <thread>
#ifdef _WIN32
#include <windows.h>
#else
#include <fcntl.h>
#include <spawn.h>
#include <sys/wait.h>
extern char **environ;
#endif
namespace taosu {
namespace {
#ifdef _WIN32
std::wstring quoted(const std::wstring &text) {
	std::wstring result = L"\"";
	size_t backslashes = 0;
	for (auto c : text) {
		if (c == L'\\') { ++backslashes; continue; }
		result.append(backslashes * (c == L'"' ? 2 : 1), L'\\'); backslashes = 0;
		if (c == L'"') result += L'\\';
		result += c;
	}
	result.append(backslashes * 2, L'\\'); result += L'"'; return result;
}
#endif
void start_service(const std::filesystem::path &installation, const std::filesystem::path &user) {
#ifdef _WIN32
	auto executable = installation / L"TaosuCore.exe";
	std::wstring command = quoted(executable.wstring()) + L" --resources " + quoted((installation / L"resources").wstring()) + L" --data " + quoted(user.wstring());
	STARTUPINFOW startup{}; startup.cb = sizeof(startup);
	PROCESS_INFORMATION process{};
	if (!CreateProcessW(executable.c_str(), command.data(), nullptr, nullptr, FALSE, CREATE_NO_WINDOW, nullptr, installation.c_str(), &startup, &process)) throw std::runtime_error("无法启动共享输入核心");
	CloseHandle(process.hThread); CloseHandle(process.hProcess);
#else
	auto executable = installation / "TaosuCore";
	std::vector<std::string> arguments{executable.string(), "--resources", (installation / "resources").string(), "--data", user.string()};
	std::vector<char *> argv;
	for (auto &argument : arguments) argv.push_back(argument.data()); argv.push_back(nullptr);
	posix_spawn_file_actions_t actions;
	posix_spawn_file_actions_init(&actions);
	posix_spawn_file_actions_addopen(&actions, 0, "/dev/null", O_RDONLY, 0);
	posix_spawn_file_actions_addopen(&actions, 1, "/dev/null", O_WRONLY, 0);
	posix_spawn_file_actions_addopen(&actions, 2, "/dev/null", O_WRONLY, 0);
	pid_t pid = 0;
	int result = posix_spawn(&pid, executable.c_str(), &actions, nullptr, argv.data(), environ);
	posix_spawn_file_actions_destroy(&actions);
	if (result) throw std::runtime_error("无法启动共享输入核心");
	std::thread([pid] { int status; while (waitpid(pid, &status, 0) < 0 && errno == EINTR) {} }).detach();
#endif
}
}
RemoteSession::RemoteSession(std::filesystem::path installation, std::filesystem::path user) : installation_(std::move(installation)), user_(std::move(user)) { try { connect(); } catch (const CoreProtocolError &error) { failed(error); } }
RemoteSession::RemoteSession(CoreEndpoint endpoint) : endpoint_(std::move(endpoint)) { try { connect(); } catch (const CoreProtocolError &error) { failed(error); } }
RemoteSession::~RemoteSession() {
	if (client_) { try { CoreRequest r; r.operation = CoreOperation::Close; r.session = session_; client_->call(r); } catch (...) {} }
}
void RemoteSession::connect() {
	if (restart_required_) throw CoreProtocolError();
	if (client_) return;
	if (endpoint_) { client_ = std::make_unique<CoreClient>(*endpoint_); } else {
		auto path = user_ / "tmp/core.json";
		auto existing = [&] {
			auto endpoint = CoreEndpoint::parse(read_optional_file(path));
			return std::make_unique<CoreClient>(endpoint);
		};
		try { client_ = existing(); } catch (const CoreProtocolError &) { throw; } catch (...) {
			start_service(installation_, user_);
			auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(10);
			while (!client_ && std::chrono::steady_clock::now() < deadline) {
				try { client_ = existing(); } catch (const CoreProtocolError &) { throw; } catch (...) { std::this_thread::sleep_for(std::chrono::milliseconds(20)); }
			}
			if (!client_) throw std::runtime_error("共享输入核心启动失败");
		}
	}
	try {
		CoreRequest open; open.operation = CoreOperation::Open;
		auto response = client_->call(open);
		if (!response.session || !response.view) throw std::runtime_error("核心会话创建失败");
		session_ = response.session;
		// Reconnection keeps persistent mode but never restores/replays preedit.
		CoreRequest restore; restore.operation = CoreOperation::RestoreMode; restore.session = session_; restore.mode = mode_;
		apply(client_->call(restore));
	} catch (...) { client_.reset(); session_ = 0; throw; }
}
void RemoteSession::apply(const CoreResponse &response) {
	if (response.view) view_ = *response.view;
	marked_ = response.marked_text; phase_ = static_cast<Phase>(response.phase); mode_ = response.mode; view_bytes_ = response.view_bytes;
	if (!view_.editing_phrase && !view_.calculating && !view_.showing_calendar && !view_.selecting_datetime) view_.composition = marked_;
}
void RemoteSession::failed(const std::exception &error) {
	if (dynamic_cast<const CoreRequestError *>(&error)) { view_.notice = error.what(); return; }
	restart_required_ = restart_required_ || dynamic_cast<const CoreProtocolError *>(&error);
	cleanup_ = true; client_.reset(); session_ = 0; view_ = {}; marked_.clear(); view_bytes_.clear(); phase_ = Phase::Normal;
	view_.mode = mode_.current; view_.notice = restart_required_ ? restart_application_notice : "输入核心连接中断，请重新输入";
}
CoreResponse RemoteSession::invoke(CoreRequest request) {
	connect(); request.session = session_;
	auto response = client_->call(request); apply(response); return response;
}
Result RemoteSession::handle(Event event) {
	try { CoreRequest r; r.operation = CoreOperation::Handle; r.event = event; return invoke(r).result; }
	catch (const std::exception &error) { failed(error); return {false, {}, true, view_.notice}; }
}
Result RemoteSession::deactivate() {
	if (!client_) { view_ = {}; marked_.clear(); return {}; }
	try { CoreRequest r; r.operation = CoreOperation::Deactivate; return invoke(r).result; }
	catch (const std::exception &error) { failed(error); return {}; }
}
void RemoteSession::discard() {
	if (!client_) { view_ = {}; marked_.clear(); return; }
	try { CoreRequest r; r.operation = CoreOperation::Discard; (void)invoke(r); }
	catch (const std::exception &error) { failed(error); }
}
bool RemoteSession::wants_event(const Event &event) {
	try { CoreRequest r; r.operation = CoreOperation::TestKey; r.event = event; return invoke(r).result.handled; }
	catch (const std::exception &error) { failed(error); return false; }
}
bool RemoteSession::poll() {
	if (!client_) return cleanup_;
	try { auto previous = view_bytes_; CoreRequest r; r.operation = CoreOperation::Poll; (void)invoke(r); return previous != view_bytes_; }
	catch (const std::exception &error) { failed(error); return true; }
}
void RemoteSession::restore_mode(InputModeState mode) {
	CoreRequest r; r.operation = CoreOperation::RestoreMode; r.mode = mode;
	try { (void)invoke(r); } catch (const std::exception &error) { failed(error); }
}
void RemoteSession::request_reload() {
	try { CoreRequest r; r.operation = CoreOperation::Reload; (void)invoke(r); }
	catch (const std::exception &error) { failed(error); }
}
void RemoteSession::delete_phrase(const std::u16string &word, const std::string &code) {
	try { CoreRequest r; r.operation = CoreOperation::Exclude; r.word = to_utf8(word); r.code = code; (void)invoke(r); }
	catch (const std::exception &error) { failed(error); }
}
std::u16string RemoteSession::document_composition() const { return view_.editing_phrase || view_.calculating || view_.showing_calendar || view_.selecting_datetime ? std::u16string{} : marked_; }
} // namespace taosu
