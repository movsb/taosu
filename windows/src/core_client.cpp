#include "core_client.h"
#include "json.h"
#include "text.h"
#include <algorithm>
#include <chrono>
#include <cstring>
#include <limits>
#include <mutex>
#ifdef _WIN32
#include <winsock2.h>
#include <ws2tcpip.h>
#else
#include <arpa/inet.h>
#include <cerrno>
#include <fcntl.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <sys/socket.h>
#include <unistd.h>
#endif
namespace taosu {
namespace {
constexpr uint32_t version = 3, max_frame = 1024 * 1024;
using Clock = std::chrono::steady_clock;
#ifdef _WIN32
using Socket = SOCKET;
constexpr Socket invalid_socket = INVALID_SOCKET;
void socket_close(Socket socket) { closesocket(socket); }
int last_error() { return WSAGetLastError(); }
bool interrupted(int error) { return error == WSAEINTR; }
bool would_block(int error) { return error == WSAEWOULDBLOCK || error == WSAEINPROGRESS; }
#else
using Socket = int;
constexpr Socket invalid_socket = -1;
void socket_close(Socket socket) { ::close(socket); }
int last_error() { return errno; }
bool interrupted(int error) { return error == EINTR; }
bool would_block(int error) { return error == EAGAIN || error == EWOULDBLOCK || error == EINPROGRESS; }
#endif
void wait_socket(Socket socket, bool writing, Clock::time_point deadline) {
	for (;;) {
		auto remaining = std::chrono::duration_cast<std::chrono::microseconds>(deadline - Clock::now()).count();
		if (remaining <= 0) throw std::runtime_error("核心服务响应超时");
#ifdef _WIN32
		fd_set set, errors;
		FD_ZERO(&set); FD_SET(socket, &set); FD_ZERO(&errors); FD_SET(socket, &errors);
		timeval timeout{static_cast<long>(remaining / 1000000), static_cast<long>(remaining % 1000000)};
		int ready = select(0, writing ? nullptr : &set, writing ? &set : nullptr, &errors, &timeout);
		if (ready > 0 && !FD_ISSET(socket, &errors)) return;
#else
		pollfd item{socket, static_cast<short>(writing ? POLLOUT : POLLIN), 0};
		int ready = ::poll(&item, 1, static_cast<int>((remaining + 999) / 1000));
		if (ready > 0 && (item.revents & item.events)) return;
#endif
		if (ready < 0 && interrupted(last_error())) continue;
		throw std::runtime_error("核心连接已中断或超时");
	}
}
struct Encoder {
	std::string data;
	void byte(uint8_t value) { data += static_cast<char>(value); }
	void boolean(bool value) { byte(value ? 1 : 0); }
	void number(uint64_t value, size_t bytes) {
		for (size_t i = bytes; i > 0; --i) byte(static_cast<uint8_t>(value >> ((i - 1) * 8)));
	}
	void text(const std::string &text) {
		if (text.size() > max_frame) throw std::runtime_error("核心消息字符串过长");
		(void)from_utf8(text);
		number(text.size(), 4); data += text;
	}
};
struct Decoder {
	const std::string &data;
	size_t position = 0;
	uint64_t number(size_t bytes) {
		if (bytes > data.size() - position) throw std::runtime_error("核心响应被截断");
		uint64_t value = 0;
		while (bytes--) value = (value << 8) | static_cast<unsigned char>(data[position++]);
		return value;
	}
	bool boolean() { auto v = number(1); if (v > 1) throw std::runtime_error("核心布尔值无效"); return v != 0; }
	std::string text() {
		auto size = number(4);
		if (size > data.size() - position) throw std::runtime_error("核心字符串长度无效");
		auto value = data.substr(position, static_cast<size_t>(size)); position += static_cast<size_t>(size);
		(void)from_utf8(value); return value;
	}
};
CoreResponse decode(const std::string &data, uint64_t sequence) {
	Decoder d{data};
	if (d.number(1) != 2) throw std::runtime_error("核心响应类型无效");
	if (d.number(4) != version) throw CoreProtocolError();
	if (d.number(8) != sequence) throw std::runtime_error("核心响应序号不匹配");
	CoreResponse r;
	r.session = d.number(8);
	auto error = d.text();
	r.result.handled = d.boolean(); r.result.commit = from_utf8(d.text()); r.result.beep = d.boolean();
	if (d.boolean()) {
		size_t start = d.position;
		CandidateView view;
		auto mode = d.number(1);
		view.mode = static_cast<Mode>(mode); view.composition = from_utf8(d.text()); r.marked_text = from_utf8(d.text());
		auto count = d.number(4);
		if (count > 5) throw std::runtime_error("核心候选数量无效");
		for (uint64_t i = 0; i < count; ++i) {
			CandidateView::Row row;
			row.text = from_utf8(d.text()); row.hint = d.text(); row.selected = d.boolean(); view.rows.push_back(std::move(row));
		}
		auto page = d.number(8), total = d.number(8);
		if (page > std::numeric_limits<size_t>::max() / 5 || total > std::numeric_limits<size_t>::max()) throw std::runtime_error("核心候选索引超限");
		view.page = static_cast<size_t>(page); view.total = static_cast<size_t>(total);
		view.notice = d.text(); view.busy = d.boolean(); view.phrase = from_utf8(d.text());
		view.editing_phrase = d.boolean(); view.deletion_allowed = d.boolean();
		r.phase = static_cast<uint8_t>(d.number(1));
		auto persistent = d.number(1), previous = d.number(1);
		if (mode > 2 || r.phase > 8 || persistent > 2 || previous > 1) throw std::runtime_error("核心视图字段无效");
		view.calculating = r.phase == 6;
		view.showing_calendar = r.phase == 7;
		view.selecting_datetime = r.phase == 8;
		r.mode = {static_cast<Mode>(persistent), static_cast<Mode>(previous)};
		r.result.hint = view.notice;
		r.view = std::move(view); r.view_bytes = data.substr(start, d.position - start);
	}
	if (d.position != data.size()) throw std::runtime_error("核心响应含有未知字段");
	if (!error.empty()) throw CoreRequestError(error);
	return r;
}
} // namespace
struct CoreClient::State {
	Socket socket = invalid_socket;
	std::mutex mutex;
#ifdef _WIN32
	bool initialized = false;
	State() { WSADATA data{}; if (WSAStartup(MAKEWORD(2, 2), &data)) throw std::runtime_error("无法初始化本机网络"); initialized = true; }
#endif
	~State() {
		if (socket != invalid_socket) socket_close(socket);
#ifdef _WIN32
		if (initialized) WSACleanup();
#endif
	}
	void transfer(char *data, size_t size, bool writing, Clock::time_point deadline) {
		while (size) {
			wait_socket(socket, writing, deadline);
			int count = writing ? ::send(socket, data, static_cast<int>(size), 0) : ::recv(socket, data, static_cast<int>(size), 0);
			if (count < 0 && (interrupted(last_error()) || would_block(last_error()))) continue;
			if (count <= 0) throw std::runtime_error("核心响应连接已关闭");
			data += count; size -= static_cast<size_t>(count);
		}
	}
};
CoreEndpoint CoreEndpoint::parse(const std::string &text) {
	auto value = Json::parse(text);
	const auto &o = value.object();
	if (std::get<Json::Number>(o.at("version").value).text != "3") throw CoreProtocolError();
	return {o.at("address").string(), o.at("token").string()};
}
CoreClient::CoreClient(const CoreEndpoint &endpoint) : state_(std::make_unique<State>()) {
	if (endpoint.address.rfind("127.0.0.1:", 0) != 0 || endpoint.token.size() < 32) throw std::runtime_error("核心服务地址或凭证无效");
	auto port_text = endpoint.address.substr(10);
	if (port_text.empty() || port_text.find_first_not_of("0123456789") != std::string::npos) throw std::runtime_error("核心端口无效");
	auto port = std::stoul(port_text);
	if (!port || port > 65535) throw std::runtime_error("核心端口无效");
	state_->socket = ::socket(AF_INET, SOCK_STREAM, IPPROTO_TCP);
	if (state_->socket == invalid_socket) throw std::runtime_error("无法创建核心连接");
	int enabled = 1;
#ifdef _WIN32
	u_long nonblocking = 1;
	if (ioctlsocket(state_->socket, FIONBIO, &nonblocking)) throw std::runtime_error("无法配置核心连接");
#else
	if (fcntl(state_->socket, F_SETFL, O_NONBLOCK) || fcntl(state_->socket, F_SETFD, FD_CLOEXEC)) throw std::runtime_error("无法配置核心连接");
#ifdef SO_NOSIGPIPE
	if (setsockopt(state_->socket, SOL_SOCKET, SO_NOSIGPIPE, &enabled, sizeof(enabled))) throw std::runtime_error("无法保护核心连接");
#endif
#endif
	if (setsockopt(state_->socket, IPPROTO_TCP, TCP_NODELAY, reinterpret_cast<const char *>(&enabled), sizeof(enabled))) throw std::runtime_error("无法配置核心小消息传输");
	sockaddr_in address{}; address.sin_family = AF_INET; address.sin_port = htons(static_cast<uint16_t>(port));
	inet_pton(AF_INET, "127.0.0.1", &address.sin_addr);
	if (::connect(state_->socket, reinterpret_cast<const sockaddr *>(&address), sizeof(address))) {
		if (!would_block(last_error())) throw std::runtime_error("无法连接核心服务");
		wait_socket(state_->socket, true, Clock::now() + std::chrono::milliseconds(250));
		int error = 0;
#ifdef _WIN32
		int size = sizeof(error);
#else
		socklen_t size = sizeof(error);
#endif
		if (getsockopt(state_->socket, SOL_SOCKET, SO_ERROR, reinterpret_cast<char *>(&error), &size) || error) throw std::runtime_error("无法连接核心服务");
	}
	CoreRequest auth; auth.operation = CoreOperation::Authenticate; auth.token = endpoint.token; call(auth);
}
CoreClient::~CoreClient() = default;
void CoreClient::close() { if (state_->socket != invalid_socket) { socket_close(state_->socket); state_->socket = invalid_socket; } }
CoreResponse CoreClient::call(const CoreRequest &request) {
	std::lock_guard<std::mutex> guard(state_->mutex);
	try {
		if (state_->socket == invalid_socket || sequence_ == std::numeric_limits<uint64_t>::max()) throw std::runtime_error("核心连接不可用");
		Encoder e;
		e.byte(1); e.number(version, 4); e.number(++sequence_, 8); e.number(request.session, 8);
		e.byte(static_cast<uint8_t>(request.operation)); e.text(request.token); e.boolean(request.event.has_value());
		if (request.event) {
			const auto &event = *request.event;
			e.byte(static_cast<uint8_t>(event.key)); e.text(event.key == Key::Text ? std::string(1, event.text) : ""); e.boolean(event.shortcut); e.boolean(event.caps_lock);
		}
		e.text(request.word); e.text(request.code); e.byte(static_cast<uint8_t>(request.mode.current)); e.byte(static_cast<uint8_t>(request.mode.previous_chinese));
		if (e.data.size() > max_frame) throw std::runtime_error("核心请求过大");
		Encoder frame; frame.number(e.data.size(), 4); frame.data += e.data;
		auto deadline = Clock::now() + std::chrono::milliseconds(250);
		state_->transfer(frame.data.data(), frame.data.size(), true, deadline);
		std::string header(4, '\0'); state_->transfer(header.data(), 4, false, deadline); Decoder d{header}; auto size = d.number(4);
		if (!size || size > max_frame) throw std::runtime_error("核心响应长度无效");
		std::string body(static_cast<size_t>(size), '\0'); state_->transfer(body.data(), body.size(), false, deadline);
		auto result = decode(body, sequence_);
		if (request.operation != CoreOperation::Open && result.session != request.session) throw std::runtime_error("核心响应会话不匹配");
		return result;
	} catch (const CoreRequestError &) { throw; } catch (...) { close(); throw; }
}
} // namespace taosu
