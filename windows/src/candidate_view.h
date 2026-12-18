#pragma once
#include "input_types.h"
#include <cstddef>
#include <vector>

namespace taosu {
struct CandidateView {
	struct Row {
		std::u16string text;
		std::string hint;
		bool selected = false;
	};
	Mode mode = Mode::Wubi;
	std::u16string composition, phrase;
	std::vector<Row> rows;
	std::string notice;
	size_t page = 0, total = 0;
	bool busy = false;
	bool deletion_allowed = false;
	bool editing_phrase = false;
	bool calculating = false;
	bool showing_calendar = false;
	bool selecting_datetime = false;
	bool shows_header() const { return calculating || showing_calendar || editing_phrase || !phrase.empty(); }
	bool has_content() const {
		return shows_header() || !rows.empty() || !notice.empty();
	}
};
} // namespace taosu
