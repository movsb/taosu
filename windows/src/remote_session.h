#pragma once
#include "core_client.h"
#include <filesystem>
#include <memory>
namespace taosu {
// One proxy per TSF input context. It holds only rendering state and never
// performs input rules, dictionary queries or user-file writes in the DLL.
class RemoteSession {
public:
	using View = CandidateView;
	enum class Phase : uint8_t { Normal, EditingPhrase, ChoosingReading, UnicodeSearch, ExternalWords, ExternalReading, Calculation, CalendarDisplay, DateTimeSelection };
	RemoteSession(std::filesystem::path installation, std::filesystem::path user);
	explicit RemoteSession(CoreEndpoint endpoint);
	~RemoteSession();
	RemoteSession(const RemoteSession &) = delete;
	RemoteSession &operator=(const RemoteSession &) = delete;
	const View &view() const { return view_; }
	Phase phase() const { return phase_; }
	InputModeState mode_state() const { return mode_; }
	void restore_mode(InputModeState mode);
	Result handle(Event event);
	Result deactivate();
	void discard();
	bool wants_event(const Event &event);
	bool poll();
	bool needs_cleanup() const { return cleanup_; }
	void acknowledge_cleanup() { cleanup_ = false; }
	void request_reload();
	void delete_phrase(const std::u16string &word, const std::string &code = {});
	std::u16string document_composition() const;
private:
	std::filesystem::path installation_, user_;
	std::optional<CoreEndpoint> endpoint_;
	std::unique_ptr<CoreClient> client_;
	uint64_t session_ = 0;
	View view_;
	std::u16string marked_;
	std::string view_bytes_;
	Phase phase_ = Phase::Normal;
	bool cleanup_ = false;
	bool restart_required_ = false;
	InputModeState mode_;
	void connect();
	CoreResponse invoke(CoreRequest request);
	void apply(const CoreResponse &response);
	void failed(const std::exception &error);
};
} // namespace taosu
