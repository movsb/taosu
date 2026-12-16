#include "caret_visibility.h"
#include "key_tracker.h"
#include "json.h"
#include "text.h"
#include <iostream>
#include <stdexcept>
using namespace taosu;
#define CHECK(condition) do { if (!(condition)) throw std::runtime_error("host check failed at line " + std::to_string(__LINE__)); } while (false)
int main() {
	try {
		CaretVisibility caret;
		caret.update(CaretVisibility::Sample::Pending, 0); CHECK(!caret.visible(0) && caret.retry(0));
		caret.update(CaretVisibility::Sample::Visible, 10);
		caret.update(CaretVisibility::Sample::Pending, 20); CHECK(caret.visible(100));
		caret.update(CaretVisibility::Sample::Pending, 150); CHECK(!caret.visible(220) && caret.retry(220));
		CHECK(!caret.retry(520));
		caret.update(CaretVisibility::Sample::Visible, 600); CHECK(caret.visible(10000) && !caret.retry(10000));
		caret.update(CaretVisibility::Sample::Hidden, 10001);
		caret.update(CaretVisibility::Sample::Pending, 10002); CHECK(!caret.visible(10002));
		caret.update(CaretVisibility::Sample::Visible, 11000); caret.reset(); CHECK(!caret.visible(11000) && !caret.retry(11000));
		KeyTracker tracker; using M = KeyTracker::Modifier;
		tracker.modifier_down(M::LeftShift); CHECK(tracker.modifier_up(M::LeftShift)->key == Key::LeftShift);
		CHECK(!tracker.modifier_up(M::LeftShift));
		tracker.modifier_down(M::RightShift); tracker.key_down({Key::Text, 'A'}); CHECK(!tracker.modifier_up(M::RightShift));
		tracker.modifier_down(M::Other); tracker.modifier_down(M::LeftShift); CHECK(!tracker.modifier_up(M::LeftShift));
		tracker.modifier_up(M::Other);
		tracker.modifier_down(M::RightShift); tracker.reset(); CHECK(!tracker.modifier_up(M::RightShift));
		CHECK(from_utf8(to_utf8(u"字😀")) == u"字😀");
		for (const auto &invalid : {std::string("\xc0\x80", 2), std::string("\xed\xa0\x80", 3), std::string("\xf0\x9f", 2)}) {
			bool rejected = false; try { from_utf8(invalid); } catch (...) { rejected = true; } CHECK(rejected);
		}
		for (const auto &invalid : {"{", "[]x", "01", "{\"a\":1,\"a\":2}", "\"\\uD800\""}) {
			bool rejected = false; try { Json::parse(invalid); } catch (...) { rejected = true; } CHECK(rejected);
		}
		std::cout << "PASS: caret lifecycle, native modifiers, UTF-16/UTF-8 and JSON framing support\n";
		return 0;
	} catch (const std::exception &error) { std::cerr << error.what() << '\n'; return 1; }
}
