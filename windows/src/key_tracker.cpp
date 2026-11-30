#include "key_tracker.h"
namespace taosu {
void KeyTracker::modifier_down(Modifier modifier, bool repeated) {
	bool alone = !left_ && !right_ && !other_ && !repeated;
	left_tap_ = right_tap_ = false;
	if (modifier == Modifier::Other && !repeated)
		++other_;
	if (modifier == Modifier::LeftShift) {
		left_ = true;
		left_tap_ = alone;
	}
	if (modifier == Modifier::RightShift) {
		right_ = true;
		right_tap_ = alone;
	}
}
std::optional<Event> KeyTracker::modifier_up(Modifier modifier) {
	bool tap = false;
	Key key = Key::LeftShift;
	if (modifier == Modifier::LeftShift) {
		tap = left_ && left_tap_;
		left_ = left_tap_ = false;
	}
	if (modifier == Modifier::RightShift) {
		tap = right_ && right_tap_;
		right_ = right_tap_ = false;
		key = Key::RightShift;
	}
	if (modifier == Modifier::Other && other_)
		--other_;
	if (tap)
		return Event{key};
	return {};
}
Event KeyTracker::key_down(Event event) {
	left_tap_ = right_tap_ = false;
	return event;
}
void KeyTracker::reset() {
	other_ = 0;
	left_ = right_ = left_tap_ = right_tap_ = false;
}
} // namespace taosu
