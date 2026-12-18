#pragma once
#include <string>

namespace taosu {
enum class Mode { Wubi, Pinyin, English };
enum class Key {
	Other,
	Text,
	Space,
	Tab,
	Enter,
	Escape,
	Backspace,
	Up,
	Down,
	LeftShift,
	RightShift,
	Left,
	Right,
	Delete
};
struct Event {
	Key key = Key::Text;
	char text = 0;
	bool shortcut = false;
	bool caps_lock = false;
};
struct Result {
	bool handled = false;
	std::u16string commit;
	bool beep = false;
	std::string hint = {};
};
struct InputModeState {
	Mode current = Mode::Wubi, previous_chinese = Mode::Wubi;
};
} // namespace taosu
