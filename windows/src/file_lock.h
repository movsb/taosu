#pragma once
#include <filesystem>
#include <memory>
namespace taosu {
// Nonblocking OS lock; kernel releases it even if the process crashes.
class FileLock {
  public:
	explicit FileLock(const std::filesystem::path &path);
	~FileLock();
	FileLock(const FileLock &) = delete;
	FileLock &operator=(const FileLock &) = delete;

  private:
	struct State;
	std::unique_ptr<State> state_;
};
} // namespace taosu
