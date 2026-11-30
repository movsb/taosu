#include "file_lock.h"
#include <stdexcept>
#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#else
#include <fcntl.h>
#include <sys/file.h>
#include <unistd.h>
#endif
namespace taosu {
struct FileLock::State {
	bool locked = false;
#ifdef _WIN32
	HANDLE handle = INVALID_HANDLE_VALUE;
	OVERLAPPED region{};
	~State() {
		if (handle != INVALID_HANDLE_VALUE) {
			if (locked)
				UnlockFileEx(handle, 0, 1, 0, &region);
			CloseHandle(handle);
		}
	}
#else
	int descriptor = -1;
	~State() {
		if (descriptor >= 0) {
			if (locked)
				flock(descriptor, LOCK_UN);
			close(descriptor);
		}
	}
#endif
};
FileLock::FileLock(const std::filesystem::path &path)
	: state_(std::make_unique<State>()) {
	std::filesystem::create_directories(path.parent_path());
#ifdef _WIN32
	state_->handle = CreateFileW(path.c_str(), GENERIC_READ | GENERIC_WRITE,
								 FILE_SHARE_READ | FILE_SHARE_WRITE, nullptr,
								 OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);
	if (state_->handle == INVALID_HANDLE_VALUE)
		throw std::runtime_error("无法打开用户词库锁文件");
	if (!LockFileEx(state_->handle,
					LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY, 0, 1,
					0, &state_->region))
		throw std::runtime_error("用户词库正在被其他进程写入，请重试");
#else
	state_->descriptor = open(path.c_str(), O_RDWR | O_CREAT | O_CLOEXEC, 0600);
	if (state_->descriptor < 0)
		throw std::runtime_error("无法打开用户词库锁文件");
	if (flock(state_->descriptor, LOCK_EX | LOCK_NB) != 0)
		throw std::runtime_error("用户词库正在被其他进程写入，请重试");
#endif
	state_->locked = true;
}
FileLock::~FileLock() = default;
} // namespace taosu
