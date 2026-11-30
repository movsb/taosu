#include "query_service.h"
#include "text.h"
#include <chrono>
#include <stdexcept>
#include <thread>
#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#else
#include <cerrno>
#include <fcntl.h>
#include <poll.h>
#include <signal.h>
#include <spawn.h>
#include <sys/wait.h>
#include <unistd.h>
extern char **environ;
#endif
namespace taosu {
std::string run_query_process(const std::filesystem::path &executable,
							  const std::vector<std::string> &args) {
	return run_query_process_for(executable, args, std::chrono::seconds(30));
}
std::string run_query_process_for(const std::filesystem::path &executable,
								  const std::vector<std::string> &args,
								  std::chrono::milliseconds timeout,
								  Cancellation cancellation) {
	if (cancellation && cancellation->load())
		throw std::runtime_error("查询已取消");
	constexpr size_t limit = 64 * 1024 * 1024;
	const auto deadline = std::chrono::steady_clock::now() + timeout;
	std::string output;
#ifdef _WIN32
	struct Handle {
		HANDLE value = INVALID_HANDLE_VALUE;
		~Handle() {
			if (value != INVALID_HANDLE_VALUE && value != nullptr)
				CloseHandle(value);
		}
	} read, write, process, thread;
	SECURITY_ATTRIBUTES security{sizeof(SECURITY_ATTRIBUTES), nullptr, TRUE};
	if (!CreatePipe(&read.value, &write.value, &security, 0) ||
		!SetHandleInformation(read.value, HANDLE_FLAG_INHERIT, 0))
		throw std::runtime_error("创建查询管道失败");
	auto quote = [](const std::wstring &text) {
		std::wstring result = L"\"";
		size_t slashes = 0;
		for (wchar_t c : text) {
			if (c == L'\\') {
				++slashes;
				continue;
			}
			result.append(c == L'"' ? slashes * 2 + 1 : slashes, L'\\');
			slashes = 0;
			result += c;
		}
		result.append(slashes * 2, L'\\');
		return result + L'"';
	};
	std::wstring command = quote(executable.wstring());
	for (const auto &arg : args) {
		auto units = from_utf8(arg);
		command += L' ';
		command += quote(std::wstring(units.begin(), units.end()));
	}
	// Restrict handle inheritance to the output pipe.
	SIZE_T bytes = 0;
	InitializeProcThreadAttributeList(nullptr, 1, 0, &bytes);
	std::vector<unsigned char> attributes(bytes);
	auto list =
		reinterpret_cast<LPPROC_THREAD_ATTRIBUTE_LIST>(attributes.data());
	if (!InitializeProcThreadAttributeList(list, 1, 0, &bytes))
		throw std::runtime_error("初始化查询进程属性失败");
	struct Attributes {
		LPPROC_THREAD_ATTRIBUTE_LIST value;
		~Attributes() { DeleteProcThreadAttributeList(value); }
	} cleanup{list};
	HANDLE inherited[] = {write.value};
	if (!UpdateProcThreadAttribute(list, 0, PROC_THREAD_ATTRIBUTE_HANDLE_LIST,
								   inherited, sizeof(inherited), nullptr,
								   nullptr))
		throw std::runtime_error("设置查询进程句柄失败");
	STARTUPINFOEXW start{};
	start.StartupInfo.cb = sizeof(start);
	start.lpAttributeList = list;
	start.StartupInfo.dwFlags = STARTF_USESTDHANDLES;
	start.StartupInfo.hStdOutput = write.value;
	start.StartupInfo.hStdError = write.value;
	start.StartupInfo.hStdInput = nullptr;
	PROCESS_INFORMATION info{};
	if (!CreateProcessW(executable.c_str(), command.data(), nullptr, nullptr,
						TRUE, CREATE_NO_WINDOW | EXTENDED_STARTUPINFO_PRESENT,
						nullptr, nullptr, &start.StartupInfo, &info))
		throw std::runtime_error("启动查询程序失败");
	process.value = info.hProcess;
	thread.value = info.hThread;
	CloseHandle(write.value);
	write.value = INVALID_HANDLE_VALUE;
	try {
		for (;;) {
			if (cancellation && cancellation->load())
				throw std::runtime_error("查询已取消");
			if (std::chrono::steady_clock::now() >= deadline)
				throw std::runtime_error("查询超时");
			DWORD available = 0;
			if (PeekNamedPipe(read.value, nullptr, 0, nullptr, &available,
							  nullptr) &&
				available) {
				char buffer[8192];
				DWORD count = 0;
				if (!ReadFile(read.value, buffer,
							  std::min<DWORD>(available, sizeof(buffer)),
							  &count, nullptr))
					throw std::runtime_error("读取查询结果失败");
				output.append(buffer, count);
				if (output.size() > limit)
					throw std::runtime_error("查询结果过大");
				continue;
			}
			if (WaitForSingleObject(process.value, 0) == WAIT_OBJECT_0) {
				DWORD tail = 0;
				if (PeekNamedPipe(read.value, nullptr, 0, nullptr, &tail,
								  nullptr) &&
					tail)
					continue;
				break;
			}
			if (std::chrono::steady_clock::now() >= deadline)
				throw std::runtime_error("查询超时");
			std::this_thread::sleep_for(std::chrono::milliseconds(5));
		}
		DWORD status = 1;
		if (!GetExitCodeProcess(process.value, &status) || status != 0)
			throw std::runtime_error("查询失败：" + output);
	} catch (...) {
		TerminateProcess(process.value, 1);
		WaitForSingleObject(process.value, INFINITE);
		throw;
	}
#else
	int pipefd[2];
	if (pipe(pipefd) != 0)
		throw std::runtime_error("创建查询管道失败");
	posix_spawn_file_actions_t actions;
	posix_spawn_file_actions_init(&actions);
	posix_spawn_file_actions_adddup2(&actions, pipefd[1], STDOUT_FILENO);
	posix_spawn_file_actions_adddup2(&actions, pipefd[1], STDERR_FILENO);
	posix_spawn_file_actions_addclose(&actions, pipefd[0]);
	posix_spawn_file_actions_addclose(&actions, pipefd[1]);
	std::vector<std::string> storage{executable.string()};
	storage.insert(storage.end(), args.begin(), args.end());
	std::vector<char *> argv;
	for (auto &arg : storage)
		argv.push_back(arg.data());
	argv.push_back(nullptr);
	pid_t pid = 0;
	int error = posix_spawn(&pid, executable.c_str(), &actions, nullptr,
							argv.data(), environ);
	posix_spawn_file_actions_destroy(&actions);
	close(pipefd[1]);
	if (error) {
		close(pipefd[0]);
		throw std::runtime_error("启动查询程序失败");
	}
	fcntl(pipefd[0], F_SETFL, O_NONBLOCK);
	int status = 0;
	bool reaped = false, eof = false;
	try {
		while (!reaped || !eof) {
			if (cancellation && cancellation->load())
				throw std::runtime_error("查询已取消");
			char buffer[8192];
			auto count = read(pipefd[0], buffer, sizeof(buffer));
			if (count > 0) {
				output.append(buffer, static_cast<size_t>(count));
				if (output.size() > limit)
					throw std::runtime_error("查询结果过大");
			} else if (count == 0)
				eof = true;
			else if (errno != EAGAIN && errno != EINTR)
				throw std::runtime_error("读取查询结果失败");
			if (!reaped) {
				auto result = waitpid(pid, &status, WNOHANG);
				if (result == pid)
					reaped = true;
				else if (result < 0 && errno != EINTR)
					throw std::runtime_error("等待查询进程失败");
			}
			if (std::chrono::steady_clock::now() >= deadline)
				throw std::runtime_error("查询超时");
			if (count <= 0 && !eof) {
				pollfd fd{pipefd[0], POLLIN, 0};
				poll(&fd, 1, 5);
			} else if (eof && !reaped)
				std::this_thread::sleep_for(std::chrono::milliseconds(5));
		}
		close(pipefd[0]);
		pipefd[0] = -1;
		if (!WIFEXITED(status) || WEXITSTATUS(status) != 0)
			throw std::runtime_error("查询失败：" + output);
	} catch (...) {
		if (pipefd[0] >= 0)
			close(pipefd[0]);
		if (!reaped) {
			kill(pid, SIGKILL);
			while (waitpid(pid, &status, 0) < 0 && errno == EINTR) {
			}
		}
		throw;
	}
#endif
	return output;
}
} // namespace taosu
