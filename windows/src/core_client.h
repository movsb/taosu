#pragma once
#include "candidate_view.h"
#include <cstdint>
#include <memory>
#include <optional>
#include <vector>
#include <stdexcept>

namespace taosu {
enum class CoreOperation : uint8_t {
	Authenticate, Open, Handle, Deactivate, Close, Poll, Reload, Exclude,
	RestoreMode, Discard, Shutdown, Commit, TestKey
};
struct CoreEndpoint {
	std::string address, token;
	static CoreEndpoint parse(const std::string &json);
};
struct CoreRequest {
	CoreOperation operation = CoreOperation::Poll;
	uint64_t session = 0;
	std::optional<Event> event;
	std::string token, word, code;
	InputModeState mode;
};
struct CoreResponse {
	uint64_t session = 0;
	Result result;
	std::optional<CandidateView> view;
	std::u16string marked_text;
	uint8_t phase = 0;
	InputModeState mode;
	std::string view_bytes;
};
inline constexpr char restart_application_notice[] = "桃酥已更新，请重启当前应用以加载新版输入法";
class CoreProtocolError : public std::runtime_error {
public:
	CoreProtocolError() : std::runtime_error(restart_application_notice) {}
};
class CoreRequestError : public std::runtime_error {
	using std::runtime_error::runtime_error;
};
// Ordered, bounded local RPC. Transport errors close the connection; requests
// are never replayed. The caller discards native preedit before reconnecting.
class CoreClient {
	struct State;
	std::unique_ptr<State> state_;
	uint64_t sequence_ = 0;
public:
	explicit CoreClient(const CoreEndpoint &endpoint);
	~CoreClient();
	CoreClient(const CoreClient &) = delete;
	CoreClient &operator=(const CoreClient &) = delete;
	CoreResponse call(const CoreRequest &request);
	void close();
};
} // namespace taosu
