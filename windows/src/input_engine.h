#pragma once
#include "input_types.h"
#include <algorithm>
#include <functional>
#include <string>
#include <vector>

namespace taosu {
// The host delivers LeftShift/RightShift only for a completed, solitary tap.
// Text and candidate strings use UTF-16 to match Windows TSF text ranges.
class InputEngine {
  public:
	using ModeState = InputModeState;
	ModeState mode_state() const {
		return {temporary_pinyin_ ? Mode::Wubi : mode_, previous_};
	}
	void restore_mode(ModeState state);
	using Lookup =
		std::function<std::vector<Candidate>(Mode, const std::string &)>;
	explicit InputEngine(Lookup lookup) : lookup_(std::move(lookup)) {}
	Result handle(Event event);
	Mode mode() const { return mode_; }
	const std::string &composition() const { return code_; }
	const std::vector<Candidate> &candidates() const { return candidates_; }
	bool temporary_pinyin() const { return temporary_pinyin_; }
	size_t selected() const { return selected_; }
	size_t page_start() const { return selected_ / 5 * 5; }
	Result deactivate();
	void discard();
	void refresh_candidates() { refresh(); }
	void on_confirm(std::function<void(const std::u16string &)> callback) {
		confirm_ = std::move(callback);
	}

  private:
	Lookup lookup_;
	std::function<void(const std::u16string &)> confirm_;
	Mode mode_ = Mode::Wubi, previous_ = Mode::Wubi;
	bool temporary_pinyin_ = false, double_open_ = true, single_open_ = true;
	std::string code_;
	std::vector<Candidate> candidates_;
	size_t selected_ = 0;
	enum class Decimal { None, Digit, Point, DeletedPoint };
	Decimal decimal_ = Decimal::None;
	Result handle_input(Event event);
	void refresh();
	void clear();
	std::u16string raw() const;
	std::u16string accept();
	std::u16string punctuation(char text);
};
} // namespace taosu
