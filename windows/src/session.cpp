#include "session.h"
#include "file_io.h"
#include "settings.h"
#include "text.h"
#include <mutex>
#include <sstream>
#include <stdexcept>
namespace taosu {
namespace {
std::string user_file_stamp(const std::filesystem::path &directory) {
	std::ostringstream stamp;
	for (const auto *name :
		 {"manual.txt", "excluded.txt", "settings.json", "frequencies.txt"}) {
		auto path = directory / name;
		std::error_code error;
		auto status = std::filesystem::status(path, error);
		if (error == std::errc::no_such_file_or_directory) {
			stamp << "missing\n";
			continue;
		}
		if (error)
			throw std::filesystem::filesystem_error("无法检查用户词库", path,
													error);
		stamp << static_cast<int>(status.type()) << ':'
			  << static_cast<unsigned>(status.permissions()) << ':';
		if (std::filesystem::exists(status)) {
			auto time =
				std::filesystem::last_write_time(path).time_since_epoch();
			auto seconds =
				std::chrono::duration_cast<std::chrono::seconds>(time);
			auto remainder =
				std::chrono::duration_cast<std::chrono::nanoseconds>(time -
																	 seconds);
			stamp << seconds.count() << '.' << remainder.count();
		}
		if (std::filesystem::is_regular_file(status))
			stamp << ':' << std::filesystem::file_size(path);
		stamp << '\n';
	}
	return stamp.str();
}
std::shared_ptr<UserData>
shared_user_data(const std::filesystem::path &directory) {
	static std::mutex mutex;
	static std::map<std::filesystem::path, std::weak_ptr<UserData>> stores;
	std::lock_guard<std::mutex> lock(mutex);
	auto key =
		std::filesystem::weakly_canonical(std::filesystem::absolute(directory));
	if (auto existing = stores[key].lock())
		return existing;
	auto store = std::make_shared<UserData>(UserData::load(directory));
	stores[key] = store;
	return store;
}
} // namespace

Session::Session(std::filesystem::path wubi, std::filesystem::path pinyin,
				 std::filesystem::path user)
	: wubi_path_(std::move(wubi)), pinyin_path_(std::move(pinyin)),
	  user_path_(std::move(user)), user_(shared_user_data(user_path_)),
	  engine_([this](Mode mode, const std::string &code) {
		  auto candidates = dictionary_->lookup(mode, code);
		  candidates.erase(std::remove_if(candidates.begin(), candidates.end(),
										  [&](const Candidate &c) {
											  return user_->excluded(
												  c.text,
												  mode == Mode::Wubi
													  ? code + c.remaining_code
													  : "");
										  }),
						   candidates.end());
		  user_->rank(candidates, mode, code);
		  return candidates;
	  }) {
	reload_impl(false);
	engine_.on_confirm([this](const std::u16string &word) {
		if (phase_ == Phase::Normal)
			user_->record(word);
	});
}
Session::View Session::view() const {
	View result;
	result.mode = engine_.mode();
	result.editing_phrase =
		phase_ == Phase::EditingPhrase || phase_ == Phase::ChoosingReading;
	result.deletion_allowed =
		phase_ == Phase::Normal && !engine_.candidates().empty();
	result.phrase = phrase_;
	result.notice = notice_;
	result.busy = query_pending_ || reload_pending();
	result.composition = from_utf8(engine_.composition());
	if (engine_.temporary_pinyin())
		result.composition = u";" + result.composition;
	size_t selected = 0;
	if (phase_ == Phase::ChoosingReading || phase_ == Phase::ExternalReading) {
		selected = reading_selected_;
		result.total = readings_.size();
		size_t start = selected / 5 * 5;
		for (size_t i = start; i < result.total && i < start + 5; ++i)
			result.rows.push_back(
				{from_utf8(readings_.at(i)), "", i == selected});
	} else if (phase_ == Phase::UnicodeSearch) {
		result.composition = from_utf8("u?" + unicode_query_);
		selected = choice_selected_;
		result.total = unicode_.size();
		size_t start = selected / 5 * 5;
		for (size_t i = start; i < result.total && i < start + 5; ++i)
			result.rows.push_back(
				{unicode_[i].text,
				 unicode_[i].codepoints + "\t" + unicode_[i].name,
				 i == selected});
	} else if (phase_ == Phase::ExternalWords) {
		selected = choice_selected_;
		result.total = external_.words.size();
		size_t start = selected / 5 * 5;
		for (size_t i = start; i < result.total && i < start + 5; ++i)
			result.rows.push_back({external_.words[i], "", i == selected});
	} else {
		selected = engine_.selected();
		result.total = engine_.candidates().size();
		size_t start = selected / 5 * 5;
		for (size_t i = start; i < result.total && i < start + 5; ++i)
			result.rows.push_back({engine_.candidates()[i].text,
								   engine_.candidates()[i].remaining_code,
								   i == selected});
	}
	result.page = selected / 5;
	return result;
}
std::u16string Session::document_composition() const {
	if (phase_ == Phase::EditingPhrase || phase_ == Phase::ChoosingReading)
		return {};
	return view().composition;
}
bool Session::wants_event(const Event &event) const {
	if (event.shortcut || event.caps_lock)
		return false;
	if (phase_ != Phase::Normal)
		return true;
	if (engine_.mode() == Mode::English)
		return false;
	bool composing =
		!engine_.composition().empty() || engine_.temporary_pinyin();
	if (event.key == Key::Text) {
		char c = event.text;
		if (composing || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'))
			return true;
		return std::string(",.?!:;\\()[]<>^_$~`\"'").find(c) !=
			   std::string::npos;
	}
	return composing && event.key != Key::Other;
}
void Session::cancel_phrase() {
	worker_.cancel();
	++query_token_;
	query_pending_ = false;
	phase_ = Phase::Normal;
	phrase_.clear();
	external_ = {};
	unicode_.clear();
	unicode_query_.clear();
	choice_selected_ = 0;
	readings_ = ManualReadings{};
	reading_selected_ = 0;
}
Result Session::deactivate() {
	Result result;
	if (phase_ == Phase::Normal)
		result = engine_.deactivate();
	else if (phase_ == Phase::ExternalWords ||
			 phase_ == Phase::ExternalReading) {
		result = engine_.handle({Key::Enter});
		engine_.discard();
	} else
		engine_.discard();
	cancel_phrase();
	notice_.clear();
	return result;
}
Result Session::choose_reading() {
	try {
		auto word = phrase_;
		bool external = phase_ == Phase::ExternalReading;
		add_phrase(word, readings_.at(reading_selected_));
		if (external)
			user_->record(word);
		cancel_phrase();
		engine_.discard();
		notice_ = "已添加";
		return {true, external ? word : std::u16string{}};
	} catch (const std::exception &error) {
		notice_ = error.what();
		return {true, {}, true};
	}
}
Result Session::handle(Event event) {
	notice_.clear();
	poll_queries();
	poll_reload();
	if (loaded_revision_ != user_->revision() && !reload_pending())
		request_reload(false);
	if (phase_ != Phase::Normal &&
		(event.shortcut || event.caps_lock || event.key == Key::LeftShift)) {
		std::u16string prefix;
		if (phase_ == Phase::ExternalWords || phase_ == Phase::ExternalReading)
			prefix = engine_.handle({Key::Enter}).commit;
		cancel_phrase();
		engine_.discard();
		auto result = engine_.handle(event);
		result.commit = prefix + result.commit;
		return result;
	}
	if (phase_ == Phase::ChoosingReading && event.key == Key::RightShift) {
		phase_ = Phase::EditingPhrase;
		readings_ = ManualReadings{};
		reading_selected_ = 0;
		engine_.discard();
		return engine_.handle(event);
	}
	if (phase_ != Phase::Normal && event.key == Key::RightShift &&
		phase_ != Phase::EditingPhrase) {
		cancel_phrase();
		return engine_.handle(event);
	}
	if (phase_ == Phase::UnicodeSearch || phase_ == Phase::ExternalWords)
		return handle_query(event);
	if (phase_ == Phase::ChoosingReading || phase_ == Phase::ExternalReading) {
		if (event.key == Key::Escape || event.key == Key::Backspace) {
			if (phase_ == Phase::ExternalReading)
				cancel_phrase();
			else
				phase_ = Phase::EditingPhrase;
			return {true, {}};
		}
		if (event.key == Key::Up) {
			if (reading_selected_)
				--reading_selected_;
			return {true, {}};
		}
		if (event.key == Key::Down) {
			if (reading_selected_ + 1 < readings_.size())
				++reading_selected_;
			return {true, {}};
		}
		if (event.key == Key::Text &&
			(event.text == ',' || event.text == '.')) {
			size_t page = reading_selected_ / 5 * 5;
			if (event.text == ',' && page >= 5)
				reading_selected_ = page - 5;
			if (event.text == '.' && page + 5 < readings_.size())
				reading_selected_ = page + 5;
			return {true, {}};
		}
		if (event.key == Key::Space)
			return choose_reading();
		if (event.key == Key::Text && event.text >= '1' && event.text <= '5') {
			size_t index = reading_selected_ / 5 * 5 +
						   static_cast<size_t>(event.text - '1');
			if (index < readings_.size()) {
				reading_selected_ = index;
				return choose_reading();
			}
		}
		if (phase_ == Phase::ExternalReading) {
			cancel_phrase();
			return handle(event);
		}
		return {true, {}};
	}
	if (phase_ == Phase::EditingPhrase) {
		if (event.key == Key::Escape) {
			cancel_phrase();
			engine_.discard();
			return {true, {}};
		}
		if (event.key == Key::RightShift) {
			engine_.discard();
			return engine_.handle(event);
		}
		if (event.key == Key::Backspace && engine_.composition().empty()) {
			auto chars = characters(phrase_);
			if (!chars.empty())
				phrase_.resize(phrase_.size() - chars.back().size());
			return {true, {}};
		}
		if (event.key == Key::Enter) {
			if (!engine_.composition().empty()) {
				if (engine_.candidates().empty())
					return {true, {}, true};
				auto result = engine_.handle({Key::Space});
				phrase_ += result.commit;
				return {true, {}};
			}
			try {
				if (dictionary_->contains(phrase_) ||
					user_->manual().count(phrase_))
					throw std::invalid_argument("词条已存在");
				readings_ =
					ManualReadings(phrase_, [this](const std::u16string &c) {
						return dictionary_->readings(c);
					});
				phase_ = Phase::ChoosingReading;
				reading_selected_ = 0;
			} catch (const std::exception &error) {
				notice_ = error.what();
				return {true, {}, true};
			}
			return {true, {}};
		}
		bool letter =
			event.key == Key::Text && event.text >= 'a' && event.text <= 'z';
		bool navigation = event.key == Key::Up || event.key == Key::Down ||
						  (event.key == Key::Text &&
						   (event.text == ',' || event.text == '.'));
		bool select =
			event.key == Key::Space ||
			(event.key == Key::Text && event.text >= '1' && event.text <= '5');
		if (!(letter || navigation || select || event.key == Key::Backspace ||
			  (engine_.mode() == Mode::Pinyin && event.text == '\'')))
			return {true, {}};
		if ((select || navigation) && engine_.candidates().empty())
			return {true, {}};
		auto result = engine_.handle(event);
		if (!result.commit.empty()) {
			if (is_hanzi(result.commit))
				phrase_ += result.commit;
			else {
				notice_ = "请输入汉字词语";
				result.beep = true;
			}
		}
		return {true, {}, result.beep};
	}
	if (!event.caps_lock && !event.shortcut && event.key == Key::Text &&
		event.text == '?' &&
		(engine_.composition() == "u" || engine_.composition() == "U")) {
		engine_.discard();
		phase_ = Phase::UnicodeSearch;
		unicode_query_.clear();
		unicode_.clear();
		return {true, {}};
	}
	if (event.key == Key::Text && event.text == '*' && !event.caps_lock &&
		!event.shortcut && !engine_.composition().empty() &&
		(engine_.mode() == Mode::Pinyin || engine_.composition().size() <= 4) &&
		engine_.composition().find_first_not_of(
			engine_.mode() == Mode::Pinyin
				? "abcdefghijklmnopqrstuvwxyz'"
				: "abcdefghijklmnopqrstuvwxyz") == std::string::npos) {
		if (!query_) {
			notice_ = "未配置扩展查询程序";
			return {true, {}, true};
		}
		phase_ = Phase::ExternalWords;
		choice_selected_ = 0;
		external_ = {};
		start_external();
		return {true, {}};
	}
	auto result = engine_.handle(event);
	if (!result.hint.empty())
		notice_ = result.hint;
	if (engine_.mode() == Mode::Wubi && engine_.composition() == "zm") {
		engine_.discard();
		phase_ = Phase::EditingPhrase;
		phrase_.clear();
	}
	return result;
}
void Session::start_external() {
	query_pending_ = true;
	auto service = query_;
	auto mode = engine_.mode();
	auto code = engine_.composition();
	worker_.submit(
		++query_token_, [service, mode, code](Cancellation cancellation) {
			QueryReply reply;
			reply.value = service->external(mode, code, cancellation);
			return reply;
		});
}
void Session::update_unicode() {
	worker_.cancel();
	++query_token_;
	choice_selected_ = 0;
	unicode_.clear();
	query_pending_ = false;
	if (unicode_query_.empty())
		return;
	if (!query_) {
		notice_ = "未配置 Unicode 查询程序";
		return;
	}
	auto service = query_;
	auto text = unicode_query_;
	query_pending_ = true;
	worker_.submit(query_token_, [service, text](Cancellation cancellation) {
		QueryReply reply;
		reply.value = service->unicode(text, cancellation);
		return reply;
	});
}
bool Session::poll_queries() {
	bool changed = false;
	for (auto &reply : worker_.poll()) {
		if (reply.token != query_token_)
			continue;
		changed = true;
		query_pending_ = false;
		if (!reply.error.empty()) {
			notice_ = reply.error;
			if (phase_ == Phase::ExternalWords)
				phase_ = Phase::Normal;
			continue;
		}
		if (phase_ == Phase::UnicodeSearch)
			unicode_ =
				std::get<std::vector<UnicodeCandidate>>(std::move(reply.value));
		else if (phase_ == Phase::ExternalWords) {
			external_ = std::get<ExternalResult>(std::move(reply.value));
			external_.words.erase(
				std::remove_if(external_.words.begin(), external_.words.end(),
							   [&](const std::u16string &word) {
								   return dictionary_->contains(word) ||
										  user_->manual().count(word) ||
										  user_->excluded(word);
							   }),
				external_.words.end());
			if (external_.words.empty()) {
				phase_ = Phase::Normal;
				notice_ = "没有可新增的匹配词条";
			}
		}
	}
	return changed;
}
Result Session::confirm_external() {
	if (query_pending_ || external_.words.empty())
		return {true, {}, true};
	try {
		phrase_ = external_.words.at(choice_selected_);
		readings_ = ManualReadings(phrase_, [this](const std::u16string &c) {
			auto values = dictionary_->readings(c);
			auto it = external_.readings.find(c);
			if (it != external_.readings.end())
				values.insert(values.end(), it->second.begin(),
							  it->second.end());
			return values;
		});
		phase_ = Phase::ExternalReading;
		reading_selected_ = 0;
		return {true, {}};
	} catch (const std::exception &error) {
		notice_ = error.what();
		return {true, {}, true};
	}
}
Result Session::handle_query(Event event) {
	bool unicode = phase_ == Phase::UnicodeSearch;
	size_t count = unicode ? unicode_.size() : external_.words.size();
	if (event.key == Key::Escape || (!unicode && event.key == Key::Backspace)) {
		cancel_phrase();
		return {true, {}};
	}
	if (event.key == Key::Up || event.key == Key::Down) {
		if (event.key == Key::Up && choice_selected_)
			--choice_selected_;
		if (event.key == Key::Down && choice_selected_ + 1 < count)
			++choice_selected_;
		return {true, {}};
	}
	if (event.key == Key::Text && (event.text == ',' || event.text == '.')) {
		size_t page = choice_selected_ / 5 * 5;
		if (event.text == ',' && page >= 5)
			choice_selected_ = page - 5;
		if (event.text == '.' && page + 5 < count)
			choice_selected_ = page + 5;
		return {true, {}};
	}
	if (unicode && event.key == Key::Enter) {
		if (unicode_.empty())
			return {true, {}, true};
		auto text = unicode_[choice_selected_].text;
		cancel_phrase();
		return {true, text};
	}
	if (!unicode && event.key == Key::Space)
		return confirm_external();
	if (!unicode && event.key == Key::Text && event.text >= '1' &&
		event.text <= '5') {
		size_t index =
			choice_selected_ / 5 * 5 + static_cast<size_t>(event.text - '1');
		if (index < count) {
			choice_selected_ = index;
			return confirm_external();
		}
		return {true, {}};
	}
	if (unicode) {
		if (event.key == Key::Backspace) {
			if (unicode_query_.empty()) {
				cancel_phrase();
				engine_.handle({Key::Text, 'u'});
				return {true, {}};
			}
			unicode_query_.pop_back();
		} else if (event.key == Key::Space && unicode_query_.size() < 128)
			unicode_query_ += ' ';
		else if (event.key == Key::Text && event.text >= 32 &&
				 event.text <= 126 && unicode_query_.size() < 128)
			unicode_query_ += event.text;
		else
			return {true, {}, true};
		update_unicode();
		return {true, {}};
	}
	// Editing the original code leaves external search without losing the key.
	cancel_phrase();
	return handle(event);
}
Session::Reloaded Session::load_snapshot(const std::filesystem::path &wubi,
										 const std::filesystem::path &pinyin,
										 const std::filesystem::path &user,
										 bool allow_cache) {
	auto stamp = user_file_stamp(user);
	// Share immutable snapshots between focused contexts. Never retain pointers
	// into a mutable session or hold the cache mutex during disk I/O.
	struct Cached {
		std::string stamp, notice;
		std::shared_ptr<const Dictionary> dictionary;
	};
	static std::mutex cache_mutex;
	static std::map<std::filesystem::path, Cached> cache;
	std::ostringstream signature;
	signature << stamp << wubi.u8string() << pinyin.u8string();
	for (const auto &path : {wubi, pinyin}) {
		auto time = std::filesystem::last_write_time(path).time_since_epoch();
		auto seconds = std::chrono::duration_cast<std::chrono::seconds>(time);
		signature << seconds.count() << '.'
				  << std::chrono::duration_cast<std::chrono::nanoseconds>(
						 time - seconds)
						 .count()
				  << ':' << std::filesystem::file_size(path) << '\n';
	}
	auto key = std::filesystem::absolute(user).lexically_normal();
	auto fingerprint = signature.str();
	Reloaded result{UserData::load(user), {}, "", stamp};
	if (allow_cache) {
		std::lock_guard<std::mutex> lock(cache_mutex);
		auto found = cache.find(key);
		if (found != cache.end() && found->second.stamp == fingerprint) {
			result.dictionary = found->second.dictionary;
			result.notice = found->second.notice;
			return result;
		}
	}
	for (const auto &issue : result.user.issues())
		result.notice += issue + "\n";
	Settings settings;
	try {
		settings = Settings::load(user / "settings.json");
	} catch (const std::exception &error) {
		result.notice +=
			"设置文件无效，使用默认设置：" + std::string(error.what()) + "\n";
	}
	auto dictionary =
		std::make_shared<Dictionary>(Dictionary::load(wubi, pinyin));
	dictionary->apply_user_data(result.user, settings.merge_pinyin_into_wubi);
	try {
		dictionary->merge_report().write(user / "tmp");
		atomic_write(user / "tmp/dictionary-load-issues.log", result.notice);
	} catch (const std::exception &error) {
		result.notice += "无法写入诊断日志：" + std::string(error.what());
	}
	dictionary->retain_report_examples();
	if (stamp != user_file_stamp(user))
		throw std::runtime_error("加载时用户词库发生变化，稍后重试");
	result.dictionary = std::move(dictionary);
	{
		std::lock_guard<std::mutex> lock(cache_mutex);
		if (cache.size() >= 4 && !cache.count(key))
			cache.erase(cache.begin());
		cache[key] = {fingerprint, result.notice, result.dictionary};
	}
	return result;
}
bool Session::poll_user_files(UserData::Clock::time_point now) {
	if (now - last_file_check_ < std::chrono::seconds(1))
		return false;
	last_file_check_ = now;
	try {
		auto stamp = user_file_stamp(user_path_);
		if (stamp == observed_files_)
			return false;
		observed_files_ = std::move(stamp);
		request_reload();
		return true;
	} catch (const std::exception &error) {
		notice_ = error.what();
		return true;
	}
}
void Session::request_reload(bool notify) {
	reload_notify_ = reload_notify_ || notify;
	if (reload_future_.valid()) {
		reload_again_ = true;
		return;
	}
	reload_started_revision_ = user_->revision();
	auto wubi = wubi_path_, pinyin = pinyin_path_, user = user_path_;
	reload_future_ = std::async(std::launch::async, [wubi, pinyin, user] {
		return load_snapshot(wubi, pinyin, user);
	});
}
bool Session::poll_reload() {
	if (!reload_future_.valid() || reload_future_.wait_for(std::chrono::seconds(
									   0)) != std::future_status::ready)
		return false;
	if (reload_started_revision_ != user_->revision())
		reload_again_ = true;
	try {
		auto next = reload_future_.get();
		if (!reload_again_) {
			next.user.preserve_usage(*user_);
			if (reload_notify_)
				next.user.bump_revision();
			reload_notify_ = false;
			dictionary_ = std::move(next.dictionary);
			*user_ = std::move(next.user);
			loaded_revision_ = user_->revision();
			notice_ = std::move(next.notice);
			observed_files_ = std::move(next.file_stamp);
			engine_.refresh_candidates();
		}
	} catch (const std::exception &error) {
		notice_ = error.what();
		loaded_revision_ = user_->revision();
	}
	if (reload_again_) {
		reload_again_ = false;
		request_reload(false);
	}
	return true;
}
void Session::reload() {
	if (reload_future_.valid()) {
		reload_future_.wait();
		try {
			(void)reload_future_.get();
		} catch (...) {
		}
		reload_again_ = false;
	}
	reload_impl(true);
}
void Session::reload_impl(bool announce) {
	auto next = load_snapshot(wubi_path_, pinyin_path_, user_path_, !announce);
	next.user.preserve_usage(*user_);
	if (announce)
		next.user.bump_revision();
	dictionary_ = std::move(next.dictionary);
	*user_ = std::move(next.user);
	loaded_revision_ = user_->revision();
	notice_ = std::move(next.notice);
	observed_files_ = std::move(next.file_stamp);
	last_file_check_ = UserData::Clock::now();
	engine_.refresh_candidates();
}

void Session::save_if_due() {
	if (user_->save_due())
		user_->save();
}
void Session::add_phrase(const std::u16string &word,
						 const std::string &reading) {
	if (dictionary_->contains(word))
		throw std::invalid_argument("词条已存在");
	// UserData also rejects an existing manual entry.
	user_->add_manual(word, reading);
	request_reload(false);
}
void Session::delete_phrase(const std::u16string &word,
							const std::string &code) {
	user_->exclude(word, code);
	engine_.refresh_candidates();
	request_reload(false);
}
} // namespace taosu
