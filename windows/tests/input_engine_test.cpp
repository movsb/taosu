#include "caret_visibility.h"
#include "input_engine.h"
#include <cstdlib>
#include <iostream>
using namespace taosu;
void check(bool ok) {
	if (!ok) {
		std::cerr << "input engine check failed\n";
		std::exit(1);
	}
}
int main() {
	{
		CaretVisibility caret;
		caret.update(CaretVisibility::Sample::Pending, 0);
		check(!caret.visible(0) && caret.retry(0));
		caret.update(CaretVisibility::Sample::Visible, 10);
		caret.update(CaretVisibility::Sample::Pending, 20);
		check(caret.visible(100));
		caret.update(CaretVisibility::Sample::Pending, 150);
		check(!caret.visible(220) && caret.retry(220));
		check(!caret.retry(520));
		caret.update(CaretVisibility::Sample::Visible, 600);
		check(caret.visible(10000) && !caret.retry(10000));
		caret.update(CaretVisibility::Sample::Hidden, 10001);
		caret.update(CaretVisibility::Sample::Pending, 10002);
		check(!caret.visible(10002));
		caret.update(CaretVisibility::Sample::Visible, 11000);
		caret.reset();
		check(!caret.visible(11000) && !caret.retry(11000));
	}

	InputEngine engine([](Mode mode, const std::string &code) {
		if (mode == Mode::Pinyin && code == "ni")
			return std::vector<Candidate>{{u"你", "wq"}};
		if (mode == Mode::Wubi && code == "a")
			return std::vector<Candidate>{{u"工", ""},	{u"式", "a"},
										  {u"戒", "k"}, {u"芽", "h"},
										  {u"苇", "f"}, {u"花", "w"}};
		return std::vector<Candidate>{};
	});
	auto type = [&](char c) { return engine.handle({Key::Text, c}); };
	type('a');
	check(engine.candidates().size() == 6);
	type('.');
	check(engine.selected() == 5);
	check(type('1').commit == u"花");
	check(engine.composition().empty());
	type('a');
	engine.handle({Key::Down});
	check(engine.handle({Key::Space}).commit == u"式");
	for (char c : std::string("zzzzz"))
		type(c);
	check(engine.composition() == "zzzzz");
	check(engine.handle({Key::Space}).commit == u"zzzzz");
	type(';');
	check(engine.mode() == Mode::Pinyin);
	type('n');
	type('i');
	check(engine.handle({Key::Space}).commit == u"你");
	check(engine.mode() == Mode::Wubi);
	type(';');
	check(engine.handle({Key::Enter}).commit == u"；");
	type('a');
	check(engine.handle({Key::LeftShift}).commit == u"a");
	check(!type('a').handled);
	engine.handle({Key::LeftShift});
	check(type('"').commit == u"“");
	check(type('"').commit == u"”");
	engine.deactivate();
	check(type('"').commit == u"“");
	type('a');
	check(type('!').commit == u"工！");
	type('a');
	auto shortcut = engine.handle({Key::Text, 'c', true});
	check(!shortcut.handled && shortcut.commit == u"工");
	type('a');
	engine.handle({Key::Escape});
	check(engine.composition().empty());
	engine.discard();
	for (char c : std::string("OpenAI2026's-test"))
		type(c);
	check(engine.composition() == "OpenAI2026's-test");
	check(engine.handle({Key::Enter}).commit == u"OpenAI2026's-test");
	std::u16string decimal;
	auto press = [&](Event e) {
		auto result = engine.handle(e);
		decimal += result.commit;
		if (!result.handled && e.key == Key::Text)
			decimal += static_cast<char16_t>(e.text);
		if (!result.handled && e.key == Key::Backspace && !decimal.empty())
			decimal.pop_back();
	};
	for (char c : std::string("3.14"))
		press({Key::Text, c});
	check(decimal == u"3.14");
	press({Key::Text, '.'});
	press({Key::Backspace});
	press({Key::Text, '.'});
	check(decimal == u"3.14。");
	engine.discard();
	type('a');
	check(engine.deactivate().commit == u"工");
	for (char c : std::string("P?ni3"))
		type(c);
	check(engine.handle({Key::RightShift}).commit.empty());
	engine.handle({Key::RightShift});
	for (char c : std::string("U+1F600"))
		type(c);
	check(engine.handle({Key::Space}).commit == u"😀");
	type('z');
	check(engine.handle({Key::Tab}).commit == u"\t");
	type('a');
	check(engine.handle({Key::Other}).commit == u"工");
	type('a');
	auto tab = engine.handle({Key::Tab});
	check(!tab.handled && tab.commit == u"工");

	engine.handle({Key::RightShift});
	engine.handle({Key::LeftShift});
	InputEngine next(
		[](Mode, const auto &) { return std::vector<Candidate>{}; });
	next.restore_mode(engine.mode_state());
	check(next.mode() == Mode::English);
	next.handle({Key::LeftShift});
	check(next.mode() == Mode::Pinyin);
	next.handle({Key::RightShift});
	next.handle({Key::Text, ';'});
	check(next.mode() == Mode::Pinyin &&
		  next.mode_state().current == Mode::Wubi);
	InputEngine fresh(
		[](Mode, const auto &) { return std::vector<Candidate>{}; });
	fresh.restore_mode(next.mode_state());
	check(fresh.mode() == Mode::Wubi);
}
