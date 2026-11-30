#include "session.h"
#include <algorithm>
#include <chrono>
#include <iostream>
using Clock = std::chrono::steady_clock;
static double elapsed(Clock::time_point start) {
	return std::chrono::duration<double, std::milli>(Clock::now() - start)
		.count();
}
int main(int argc, char **argv) {
	if (argc != 4)
		return 2;
	for (int pass = 0; pass < 2; ++pass) {
		auto start = Clock::now();
		taosu::Session session(argv[1], argv[2], argv[3]);
		std::cout << (pass ? "warm_context_ms=" : "cold_context_ms=")
				  << elapsed(start) << '\n';
		std::vector<double> times;
		for (int repeat = 0; repeat < 3; ++repeat) {
			for (char c : std::string("abcdefghijklmnopqrstuvwxy")) {
				session.handle({taosu::Key::Escape});
				start = Clock::now();
				session.handle({taosu::Key::Text, c});
				times.push_back(elapsed(start));
			}
		}
		std::sort(times.begin(), times.end());
		std::cout << "first_letter_p50_ms=" << times[times.size() / 2]
				  << " first_letter_max_ms=" << times.back() << '\n';
	}
}
