#include "dictionary.h"
#include "file_io.h"
#include "json.h"
#include "user_data.h"
#include <cstdlib>
#include <iostream>
#include <sstream>
using namespace taosu;
void check(bool ok) {
	if (!ok) {
		std::cerr << "dictionary check failed\n";
		std::exit(1);
	}
}
int main(int argc, char **argv) {
	std::istringstream w(
		"# comment\n工\ta\t20\r\n式\taa\t20\n工\taaa\t10\n你\twq\n坏\tABCDE\n");
	std::istringstream p("你\tni\t10\n西安\txi an\t1\ninvalid\n");
	auto dict = Dictionary::read(w, p);
	check(dict.wubi_size() == 4);
	auto results = dict.lookup(Mode::Wubi, "a");
	check(results.size() == 2 && results[0].text == u"工" &&
		  results[1].remaining_code == "a");
	results = dict.lookup(Mode::Pinyin, "ni");
	check(results.size() == 1 && results[0].remaining_code == "wq");
	check(dict.lookup(Mode::Pinyin, "xi'an")[0].text == u"西安");
	check(dict.lookup(Mode::English, "a").empty());
	InputEngine engine(
		[&](Mode m, const std::string &c) { return dict.lookup(m, c); });
	engine.handle({Key::Text, 'a'});
	check(engine.handle({Key::Space}).commit == u"工");
	std::istringstream weighted_w(
		"甲\ta\t1\n乙\ta\t100\n先\tab\t1\n西\taa\t1\n"),
		weighted_p("先\txian\t100\n西安\txi an\t1\n西岸\txi an\t2\n");
	auto weighted = Dictionary::read(weighted_w, weighted_p);
	check(weighted.lookup(Mode::Wubi, "a")[0].text == u"乙");
	auto separated = weighted.lookup(Mode::Pinyin, "xi'an");
	check(separated.size() == 2 && separated[0].text == u"西岸");
	check(weighted.lookup(Mode::Pinyin, "xian")[0].text == u"先");
	std::istringstream report_w("你\twq\t1\n你\twq\t100\n好\tvb\n"),
		report_p("你好\tni hao\t100\n你龘\tni da\n你龘\tni ta\n");
	auto report_dictionary = Dictionary::read(report_w, report_p);
	auto report_dir =
		std::filesystem::temp_directory_path() /
		("taosu-report-" +
		 std::to_string(UserData::Clock::now().time_since_epoch().count()));
	report_dictionary.apply_user_data(UserData::load(report_dir));
	const auto &report = report_dictionary.merge_report();
	check(report.original_entries == 2 && report.added_phrases == 1 &&
		  report.skipped_phrases == 1);
	check(report.added[0].word == u"你好" && report.added[0].code == "wqvb" &&
		  report.added[0].roots.at(u"你") == "wq");
	check(report.skipped[0].missing.size() == 1 &&
		  report.skipped[0].missing[0] == u"龘");
	report.write(report_dir);
	auto json = Json::parse(
		read_optional_file(report_dir / "dictionary-merge-report.json"));
	check(json.object().at("new_phrases").array().size() == 1);
	check(json.object()
			  .at("skipped")
			  .array()[0]
			  .object()
			  .at("missing_characters")
			  .array()[0]
			  .string() == "龘");
	check(read_optional_file(report_dir / "dictionary-merge-report.md")
			  .find("你好") != std::string::npos);
	std::filesystem::remove_all(report_dir);
	if (argc == 3) {
		auto real = Dictionary::load(argv[1], argv[2]);
		check(real.wubi_size() > 1000 && real.pinyin_size() > 1000);
		check(!real.lookup(Mode::Wubi, "im").empty());
		check(!real.lookup(Mode::Pinyin, "nihao").empty());
		real.apply_user_data(
			UserData::load(std::filesystem::temp_directory_path() /
						   "taosu-empty-dictionary-user"));
		std::cout << "original: " << real.merge_report().original_entries
				  << ", merged: " << real.merge_report().added_phrases
				  << " new words\n";
		std::cout << real.wubi_size() << " Wubi, " << real.pinyin_size()
				  << " Pinyin records\n";
	}
}
