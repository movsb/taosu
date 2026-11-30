#pragma once
#include "input_engine.h"
#include <optional>
namespace taosu {
// Host supplies translated text/key, plus physical Shift identity on down/up.
// Repeat, combined modifiers and intervening keys cancel a solitary Shift tap.
class KeyTracker {
  public:
	enum class Modifier { LeftShift, RightShift, Other };
	void modifier_down(Modifier modifier, bool repeated = false);
	std::optional<Event> modifier_up(Modifier modifier);
	Event key_down(Event event);
	void reset();

  private:
	unsigned other_ = 0;
	bool left_ = false, right_ = false, left_tap_ = false, right_tap_ = false;
};
} // namespace taosu
