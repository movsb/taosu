#include "input_engine.h"
#include "special_input.h"
#include <stdexcept>
#include <utility>

namespace taosu {
void InputEngine::restore_mode(ModeState state) {
	if (!code_.empty() || temporary_pinyin_)
		throw std::logic_error("不能在预编辑期间恢复模式");
	if (state.previous_chinese == Mode::English)
		throw std::invalid_argument("上次中文模式不能为英文");
	discard();
	mode_ = state.current;
	previous_ = state.previous_chinese;
}
std::u16string InputEngine::raw() const {
	return std::u16string(code_.begin(), code_.end());
}
void InputEngine::refresh() {
	candidates_ =
		code_.empty() ? std::vector<Candidate>{} : lookup_(mode_, code_);
	selected_ = 0;
}
void InputEngine::clear() {
	code_.clear();
	candidates_.clear();
	selected_ = 0;
	if (temporary_pinyin_) {
		mode_ = Mode::Wubi;
		temporary_pinyin_ = false;
	}
}
void InputEngine::discard() {
	clear();
	double_open_ = single_open_ = true;
	decimal_ = Decimal::None;
}
Result InputEngine::deactivate() {
	bool special = code_.size() >= 2 &&
				   (((code_[0] == 'u' || code_[0] == 'U') && code_[1] == '+') ||
					((code_[0] == 'p' || code_[0] == 'P') && code_[1] == '?'));
	auto text = special ? std::u16string{} : accept();
	discard();
	return {false, text};
}
std::u16string InputEngine::accept() {
	auto text = candidates_.empty() ? raw() : candidates_[selected_].text;
	if (!candidates_.empty() && confirm_)
		confirm_(text);
	clear();
	return text;
}
std::u16string InputEngine::punctuation(char text) {
	switch (text) {
	case ',':
		return u"，";
	case '.':
		return u"。";
	case '?':
		return u"？";
	case '!':
		return u"！";
	case ':':
		return u"：";
	case ';':
		return u"；";
	case '\\':
		return u"、";
	case '(':
		return u"（";
	case ')':
		return u"）";
	case '[':
		return u"【";
	case ']':
		return u"】";
	case '<':
		return u"《";
	case '>':
		return u"》";
	case '^':
		return u"……";
	case '_':
		return u"——";
	case '$':
		return u"￥";
	case '~':
		return u"～";
	case '`':
		return u"`";
	case '"':
		double_open_ = !double_open_;
		return double_open_ ? u"”" : u"“";
	case '\'':
		single_open_ = !single_open_;
		return single_open_ ? u"’" : u"‘";
	default:
		return {};
	}
}
Result InputEngine::handle(Event e) {
	auto result = handle_input(e);
	if (e.key == Key::LeftShift || e.key == Key::RightShift || e.shortcut ||
		mode_ == Mode::English)
		decimal_ = Decimal::None;
	else if (!result.handled && e.key == Key::Backspace &&
			 decimal_ == Decimal::Point)
		decimal_ = Decimal::DeletedPoint;
	else {
		auto output = result.commit;
		if (output.empty() && !result.handled && e.key == Key::Text)
			output = std::u16string(1, static_cast<char16_t>(e.text));
		if (output == u"." && e.key == Key::Text && e.text == '.' &&
			!e.caps_lock && decimal_ == Decimal::Digit)
			decimal_ = Decimal::Point;
		else if (!output.empty() && output.back() >= u'0' &&
				 output.back() <= u'9')
			decimal_ = Decimal::Digit;
		else
			decimal_ = Decimal::None;
	}
	if (!result.commit.empty()) {
		auto last = result.commit.back();
		if (last == u'“' || last == u'‘')
			result.hint = "左";
		if (last == u'”' || last == u'’')
			result.hint = "右";
	}
	if (e.key == Key::LeftShift || e.key == Key::RightShift ||
		(e.key == Key::Text && e.text == ';' && temporary_pinyin_))
		result.hint = mode_ == Mode::English  ? "英"
					  : mode_ == Mode::Pinyin ? "拼"
											  : "五";
	return result;
}
Result InputEngine::handle_input(Event e) {
	if (e.key == Key::LeftShift || e.key == Key::RightShift) {
		bool special = code_.rfind("u+", 0) == 0 || code_.rfind("U+", 0) == 0 ||
					   code_.rfind("p?", 0) == 0 || code_.rfind("P?", 0) == 0;
		auto text = special ? std::u16string{} : raw();
		clear();
		double_open_ = single_open_ = true;
		if (e.key == Key::LeftShift) {
			if (mode_ == Mode::English)
				mode_ = previous_;
			else {
				previous_ = mode_;
				mode_ = Mode::English;
			}
		} else {
			mode_ = mode_ == Mode::Pinyin ? Mode::Wubi : Mode::Pinyin;
			previous_ = mode_;
		}
		return {true, text};
	}
	if (e.shortcut || e.caps_lock) {
		bool special = code_.rfind("u+", 0) == 0 || code_.rfind("U+", 0) == 0 ||
					   code_.rfind("p?", 0) == 0 || code_.rfind("P?", 0) == 0;
		auto text = special ? std::u16string{} : accept();
		clear();
		return {false, text};
	}
	if (mode_ == Mode::English)
		return {};
	const bool hex = code_.rfind("u+", 0) == 0 || code_.rfind("U+", 0) == 0;
	const bool tones = code_.rfind("p?", 0) == 0 || code_.rfind("P?", 0) == 0;
	if (hex || tones) {
		if (e.key == Key::Escape) {
			clear();
			return {true, {}};
		}
		if (e.key == Key::Backspace) {
			code_.pop_back();
			refresh();
			return {true, {}};
		}
		if (e.key == Key::Enter || (hex && e.key == Key::Space)) {
			auto text = hex ? unicode_codepoint(code_.substr(2))
							: pinyin_tones(code_.substr(2));
			if (!text)
				return {true, {}, true};
			clear();
			return {true, *text};
		}
		if (tones && e.key == Key::Space) {
			code_ += ' ';
			return {true, {}};
		}
		if (e.key != Key::Text)
			return {true, {}, true};
		char c = e.text;
		if (hex && (code_.size() >= 8 ||
					!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') ||
					  (c >= 'A' && c <= 'F'))))
			return {true, {}, true};
		if (tones && !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
					   (c >= '1' && c <= '5') || c == '\''))
			return {true, {}, true};
		code_ += c;
		return {true, {}};
	}
	if (e.key == Key::Text &&
		(((code_ == "u" || code_ == "U") && e.text == '+') ||
		 ((code_ == "p" || code_ == "P") && e.text == '?'))) {
		code_ += e.text;
		candidates_.clear();
		selected_ = 0;
		return {true, {}};
	}
	if (e.key == Key::Tab && code_ == "z") {
		clear();
		return {true, u"\t"};
	}
	if (e.key == Key::Escape) {
		bool active = !code_.empty() || temporary_pinyin_;
		clear();
		return {active, {}};
	}
	if (e.key == Key::Backspace) {
		if (code_.empty()) {
			bool active = temporary_pinyin_;
			clear();
			return {active, {}};
		}
		code_.pop_back();
		refresh();
		return {true, {}};
	}
	if (e.key == Key::Enter || e.key == Key::Space) {
		if (temporary_pinyin_ && code_.empty()) {
			clear();
			return {true, u"；"};
		}
		if (code_.empty())
			return {};
		if (e.key == Key::Space)
			return {true, accept()};
		auto text = raw();
		clear();
		return {true, text};
	}
	if (e.key == Key::Up || e.key == Key::Down) {
		if (candidates_.empty())
			return {!code_.empty(), {}};
		if (e.key == Key::Up && selected_ > 0)
			--selected_;
		if (e.key == Key::Down && selected_ + 1 < candidates_.size())
			++selected_;
		return {true, {}};
	}
	if (e.key != Key::Text)
		return {false, accept()};
	char c = e.text;
	if ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
		code_ += c;
		refresh();
		return {true, {}};
	}
	if (c == '\'' && mode_ == Mode::Pinyin && !code_.empty()) {
		code_ += c;
		refresh();
		return {true, {}};
	}
	if (!code_.empty() && candidates_.empty() && c >= 33 && c <= 126) {
		code_ += c;
		refresh();
		return {true, {}};
	}
	if (c == ';' && mode_ == Mode::Wubi && code_.empty()) {
		temporary_pinyin_ = true;
		mode_ = Mode::Pinyin;
		return {true, {}};
	}
	if (!candidates_.empty()) {
		if (c >= '1' && c <= '5') {
			size_t index = page_start() + static_cast<size_t>(c - '1');
			if (index < candidates_.size()) {
				selected_ = index;
				return {true, accept()};
			}
			return {true, {}};
		}
		if (c == ',' || c == '.') {
			size_t start = page_start();
			if (c == ',' && start >= 5)
				selected_ = start - 5;
			if (c == '.' && start + 5 < candidates_.size())
				selected_ = start + 5;
			return {true, {}};
		}
	}
	if (!candidates_.empty() && c >= '6' && c <= '9')
		return {true, {}};
	auto symbol = c == '.' && decimal_ == Decimal::Digit ? std::u16string{u"."}
														 : punctuation(c);
	if (!symbol.empty()) {
		auto text = code_.empty() ? std::u16string{} : accept();
		return {true, text + symbol};
	}
	auto text = accept();
	return {false, text};
}
} // namespace taosu
