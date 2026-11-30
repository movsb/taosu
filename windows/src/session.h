#pragma once
#include "dictionary.h"
#include "manual_readings.h"
#include "query_service.h"
#include "query_worker.h"
#include "user_data.h"
#include <future>
#include <memory>
namespace taosu {
// One session per focused input context. Keep it at a stable address (callbacks
// capture this).
class Session {
  public:
	Session(std::filesystem::path wubi, std::filesystem::path pinyin,
			std::filesystem::path user);
	Session(const Session &) = delete;
	Session &operator=(const Session &) = delete;
	InputEngine &engine() { return engine_; }
	Result handle(Event event);
	Result deactivate();
	enum class Phase {
		Normal,
		EditingPhrase,
		ChoosingReading,
		UnicodeSearch,
		ExternalWords,
		ExternalReading
	};
	Phase phase() const { return phase_; }
	const std::u16string &phrase() const { return phrase_; }
	const std::string &notice() const { return notice_; }
	size_t reading_count() const { return readings_.size(); }
	size_t reading_selected() const { return reading_selected_; }
	std::string reading_at(size_t index) const { return readings_.at(index); }
	void set_query_service(std::shared_ptr<QueryService> service) {
		query_ = std::move(service);
	}
	const std::vector<UnicodeCandidate> &unicode_candidates() const {
		return unicode_;
	}
	const std::vector<std::u16string> &external_words() const {
		return external_.words;
	}
	size_t choice_selected() const { return choice_selected_; }
	struct View {
		struct Row {
			std::u16string text;
			std::string hint;
			bool selected = false;
		};
		Mode mode = Mode::Wubi;
		std::u16string composition, phrase;
		std::vector<Row> rows;
		std::string notice;
		size_t page = 0, total = 0;
		bool busy = false;
		bool deletion_allowed = false;
		bool editing_phrase = false;
		bool shows_header() const { return editing_phrase || !phrase.empty(); }
		bool has_content() const {
			return shows_header() || !rows.empty() || !notice.empty();
		}
	};
	View view() const;
	std::u16string document_composition() const;
	bool wants_event(const Event &event) const;
	const std::string &unicode_query() const { return unicode_query_; }
	bool poll_queries();
	bool query_pending() const { return query_pending_; }
	void reload();
	void request_reload(bool notify_other_sessions = true);
	bool poll_reload();
	bool
	poll_user_files(UserData::Clock::time_point now = UserData::Clock::now());
	bool reload_pending() const { return reload_future_.valid(); }
	void save_if_due();
	void add_phrase(const std::u16string &word, const std::string &reading);
	void delete_phrase(const std::u16string &word,
					   const std::string &wubi_code = {});

  private:
	std::filesystem::path wubi_path_, pinyin_path_, user_path_;
	std::shared_ptr<UserData> user_;
	std::shared_ptr<const Dictionary> dictionary_;
	InputEngine engine_;
	Phase phase_ = Phase::Normal;
	std::u16string phrase_;
	std::string notice_;
	ManualReadings readings_;
	size_t reading_selected_ = 0;
	void cancel_phrase();
	Result choose_reading();
	uint64_t loaded_revision_ = 0;
	void reload_impl(bool announce);
	std::shared_ptr<QueryService> query_;
	ExternalResult external_;
	std::vector<UnicodeCandidate> unicode_;
	std::string unicode_query_;
	size_t choice_selected_ = 0;
	Result handle_query(Event event);
	Result confirm_external();
	void update_unicode();
	QueryWorker worker_;
	uint64_t query_token_ = 0;
	bool query_pending_ = false;
	void start_external();
	struct Reloaded {
		UserData user;
		std::shared_ptr<const Dictionary> dictionary;
		std::string notice, file_stamp;
	};
	static Reloaded load_snapshot(const std::filesystem::path &wubi,
								  const std::filesystem::path &pinyin,
								  const std::filesystem::path &user,
								  bool allow_cache = false);
	std::future<Reloaded> reload_future_;
	bool reload_again_ = false;
	bool reload_notify_ = false;
	std::string observed_files_;
	UserData::Clock::time_point last_file_check_{};
	uint64_t reload_started_revision_ = 0;
};
} // namespace taosu
