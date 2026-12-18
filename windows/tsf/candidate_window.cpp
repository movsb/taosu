#include "candidate_window.h"
#include "text.h"
#include <algorithm>
#include <sstream>
#include <cwchar>
namespace taosu::win {
namespace {
std::atomic<unsigned> live_windows{0};

std::wstring wide(const std::u16string &value) {
	return {value.begin(), value.end()};
}
std::wstring wide(const std::string &value) { return wide(from_utf8(value)); }
bool dark_mode() {
	DWORD light = 1, bytes = sizeof(light);
	RegGetValueW(
		HKEY_CURRENT_USER,
		L"Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize",
		L"AppsUseLightTheme", RRF_RT_REG_DWORD, nullptr, &light, &bytes);
	return light == 0;
}
void fill(HDC dc, RECT rect, COLORREF color) {
	auto brush = CreateSolidBrush(color);
	FillRect(dc, &rect, brush);
	DeleteObject(brush);
}
std::wstring header(const CandidateView &view) {
	if (view.calculating || view.showing_calendar) return wide(view.composition);
	auto value = !view.shows_header()
					 ? std::wstring{}
					 : std::wstring(L"造词 [") +
						   (view.mode == Mode::Pinyin ? L"拼" : L"五") +
						   L"]：" + wide(view.phrase) + L"  " +
						   wide(view.composition);
	if (view.busy)
		value += L"  …";
	return value;
}
} // namespace
CandidateWindow::~CandidateWindow() {
	if (window_) {
		KillTimer(window_, 1);
		DestroyWindow(window_);
		if (--live_windows == 0)
			UnregisterClassW(class_name_.c_str(), module);
	}
	if (font_)
		DeleteObject(font_);
	if (annotation_font_)
		DeleteObject(annotation_font_);
}
bool CandidateWindow::create(std::function<void()> tick) {
	tick_ = std::move(tick);
	WNDCLASSEXW type{};
	type.cbSize = sizeof(type);
	type.hInstance = module;
	type.lpfnWndProc = procedure;
	// Side-by-side versioned DLLs in one process must not share a window
	// procedure.
	class_name_ = L"Taosu.Candidate." +
				  std::to_wstring(reinterpret_cast<uintptr_t>(module));
	type.lpszClassName = class_name_.c_str();
	type.hCursor = LoadCursorW(nullptr, IDC_ARROW);
	if (!RegisterClassExW(&type) &&
		GetLastError() != ERROR_CLASS_ALREADY_EXISTS)
		return false;
	window_ = CreateWindowExW(
		WS_EX_NOACTIVATE | WS_EX_TOPMOST | WS_EX_TOOLWINDOW, type.lpszClassName,
		L"桃酥", WS_POPUP, 0, 0, 1, 1, nullptr, nullptr, module, this);
	if (!window_) {
		window_ = nullptr;
		return false;
	}
	++live_windows;
	return SetTimer(window_, 1, 100, nullptr) != 0;
}
int CandidateWindow::scale(int value) const {
	return MulDiv(value, static_cast<int>(dpi_ ? dpi_ : 96), 96);
}
int CandidateWindow::header_rows() const {
	if (!view_.shows_header()) return 0;
	return 1 + static_cast<int>(std::count(view_.composition.begin(), view_.composition.end(), u'\n'));
}
void CandidateWindow::update_fonts() {
	auto dpi = GetDpiForWindow(window_);
	if (font_ && dpi_ == dpi)
		return;
	dpi_ = dpi;
	if (font_)
		DeleteObject(font_);
	if (annotation_font_)
		DeleteObject(annotation_font_);
	font_ =
		CreateFontW(-scale(12), 0, 0, 0, FW_NORMAL, FALSE, FALSE, FALSE,
					DEFAULT_CHARSET, OUT_DEFAULT_PRECIS, CLIP_DEFAULT_PRECIS,
					CLEARTYPE_QUALITY, DEFAULT_PITCH, L"Microsoft YaHei UI");
	annotation_font_ =
		CreateFontW(-scale(10), 0, 0, 0, FW_NORMAL, FALSE, FALSE, FALSE,
					DEFAULT_CHARSET, OUT_DEFAULT_PRECIS, CLIP_DEFAULT_PRECIS,
					CLEARTYPE_QUALITY, FIXED_PITCH, L"Consolas");
	auto dc = GetDC(window_);
	auto old = SelectObject(dc, font_);
	TEXTMETRICW metrics{};
	GetTextMetricsW(dc, &metrics);
	row_height_ = metrics.tmHeight + scale(3);
	inset_ = scale(4);
	SelectObject(dc, annotation_font_);
	SIZE number{};
	GetTextExtentPoint32W(dc, L"1 ", 2, &number);
	number_width_ = number.cx;
	SelectObject(dc, old);
	ReleaseDC(window_, dc);
}
void CandidateWindow::disconnect() {
	tick_ = {};
	reload = {};
	open_directory = {};
	delete_word = {};
	if (window_)
		KillTimer(window_, 1);
	hide();
}
void CandidateWindow::hide() {
	if (window_)
		ShowWindow(window_, SW_HIDE);
}
void CandidateWindow::update(CandidateView view, RECT caret) {
	if (view.notice != expired_hint_)
		expired_hint_.clear();
	if (!expired_hint_.empty() && view.notice == expired_hint_)
		view.notice.clear();
	bool brief = view.notice == "左" || view.notice == "右" ||
				 view.notice == "五" || view.notice == "拼" ||
				 view.notice == "英";
	hint_deadline_ = brief ? GetTickCount64() + 700 : 0;
	view_ = std::move(view);
	if (!view_.has_content()) {
		hide();
		return;
	}
	update_fonts();
	auto dc = GetDC(window_);
	auto old = SelectObject(dc, font_);
	auto measure = [&](const std::wstring &value, HFONT font) {
		SelectObject(dc, font);
		SIZE size{};
		GetTextExtentPoint32W(dc, value.c_str(), static_cast<int>(value.size()),
							  &size);
		return static_cast<int>(size.cx);
	};
	int left_width = 0, hint_width = 0, name_width = 0;
	for (const auto &row : view_.rows) {
		left_width = std::max(left_width,
							  number_width_ + measure(wide(row.text), font_));
		auto tab = row.hint.find('\t');
		hint_width = std::max(hint_width, measure(wide(row.hint.substr(0, tab)),
												  annotation_font_));
		if (tab != std::string::npos)
			name_width =
				std::max(name_width, measure(wide(row.hint.substr(tab + 1)),
											 annotation_font_));
	}
	int width = left_width + (hint_width ? scale(12) + hint_width : 0) +
				(name_width ? scale(12) + name_width : 0);
	std::wistringstream header_lines(header(view_));
	std::wstring header_line;
	while (std::getline(header_lines, header_line))
		width = std::max(width, measure(header_line, header_rows() > 1 ? annotation_font_ : font_));
	width = std::max(width, measure(wide(view_.notice), font_)) + scale(16);
	if (header_rows() > 1)
		width = std::max(width, 7 * (measure(L"00", annotation_font_) + scale(6)) + scale(16));
	width = std::max(width, scale(24));
	SelectObject(dc, old);
	ReleaseDC(window_, dc);
	int height = static_cast<int>(view_.rows.size() + header_rows() +
								  (!view_.notice.empty() ? 1 : 0)) *
					 row_height_ +
				 2 * inset_;
	MONITORINFO monitor{sizeof(MONITORINFO)};
	GetMonitorInfoW(MonitorFromRect(&caret, MONITOR_DEFAULTTONEAREST),
					&monitor);
	width = std::min(
		width, static_cast<int>(monitor.rcWork.right - monitor.rcWork.left));
	int x = std::clamp(static_cast<int>(caret.left),
					   static_cast<int>(monitor.rcWork.left),
					   static_cast<int>(monitor.rcWork.right) - width);
	int y = caret.bottom + scale(4);
	if (y + height > monitor.rcWork.bottom)
		y = caret.top - height - scale(4);
	y = std::max(y, static_cast<int>(monitor.rcWork.top));
	SetWindowPos(window_, HWND_TOPMOST, x, y, width, height,
				 SWP_NOACTIVATE | SWP_SHOWWINDOW);
	InvalidateRect(window_, nullptr, FALSE);
}
LRESULT CALLBACK CandidateWindow::procedure(HWND window, UINT message, WPARAM w,
											LPARAM l) {
	auto self = reinterpret_cast<CandidateWindow *>(
		GetWindowLongPtrW(window, GWLP_USERDATA));
	if (message == WM_NCCREATE) {
		self = static_cast<CandidateWindow *>(
			reinterpret_cast<CREATESTRUCTW *>(l)->lpCreateParams);
		self->window_ = window;
		SetWindowLongPtrW(window, GWLP_USERDATA,
						  reinterpret_cast<LONG_PTR>(self));
	}
	// A nested menu message may deactivate the service and release its window.
	auto keep = self ? self->weak_from_this().lock()
					 : std::shared_ptr<CandidateWindow>{};
	return self ? self->message(message, w, l)
				: DefWindowProcW(window, message, w, l);
}
LRESULT CandidateWindow::message(UINT message, WPARAM w, LPARAM l) {
	if (message == WM_MOUSEACTIVATE)
		return MA_NOACTIVATE;
	if (message == WM_PAINT) {
		paint();
		return 0;
	}
	if (message == WM_ERASEBKGND)
		return 1;
	if (message == WM_TIMER && w == 1) {
		if (tick_) {
			auto tick = tick_;
			tick();
		}
		if (hint_deadline_ && GetTickCount64() >= hint_deadline_) {
			expired_hint_ = view_.notice;
			view_.notice.clear();
			hint_deadline_ = 0;
			if (!view_.has_content())
				hide();
			else
				InvalidateRect(window_, nullptr, FALSE);
		}
		return 0;
	}
	if (message == WM_CONTEXTMENU) {
		POINT point{};
		GetCursorPos(&point);
		menu(point);
		return 0;
	}
	return DefWindowProcW(window_, message, w, l);
}
void CandidateWindow::paint() {
	PAINTSTRUCT state{};
	auto target = BeginPaint(window_, &state);
	RECT rect{};
	GetClientRect(window_, &rect);
	auto buffer = CreateCompatibleDC(target);
	auto bitmap = CreateCompatibleBitmap(target, rect.right, rect.bottom);
	HGDIOBJ old_bitmap = nullptr;
	auto dc = target;
	if (buffer && bitmap) {
		old_bitmap = SelectObject(buffer, bitmap);
		dc = buffer;
	}
	bool dark = dark_mode();
	fill(dc, rect, dark ? RGB(30, 30, 30) : RGB(236, 236, 236));
	auto old = SelectObject(dc, font_);
	SetBkMode(dc, TRANSPARENT);
	auto primary = dark ? RGB(199, 199, 199) : RGB(30, 30, 30);
	auto secondary = dark ? RGB(128, 128, 128) : RGB(128, 128, 128);
	auto text = [&](RECT area, const std::wstring &value, HFONT font,
					COLORREF color, UINT align = DT_LEFT) {
		SelectObject(dc, font);
		SetTextColor(dc, color);
		DrawTextW(dc, value.c_str(), static_cast<int>(value.size()), &area,
				  DT_SINGLELINE | DT_VCENTER | DT_END_ELLIPSIS | DT_NOPREFIX |
					  align);
	};
	int padding = scale(8);
	bool calculation_result = view_.calculating && view_.composition != u"z=";
	int hint_width = 0, left_width = 0;
	bool columns = false;
	auto measure = [&](const std::wstring &value, HFONT font) {
		SelectObject(dc, font);
		SIZE size{};
		GetTextExtentPoint32W(dc, value.c_str(), static_cast<int>(value.size()),
							  &size);
		return static_cast<int>(size.cx);
	};
	for (const auto &row : view_.rows) {
		left_width = std::max(left_width,
							  number_width_ + measure(wide(row.text), font_));
		auto tab = row.hint.find('\t');
		columns = columns || tab != std::string::npos;
		hint_width = std::max(hint_width, measure(wide(row.hint.substr(0, tab)),
												  annotation_font_));
	}
	if (header_rows()) {
		std::wistringstream lines(header(view_));
		std::wstring line;
		SYSTEMTIME today{};
		GetLocalTime(&today);
		bool current_month = false;
		int y = inset_, row = 0;
		int cell_width = (rect.right - 2 * padding) / 7;
		while (std::getline(lines, line)) {
			if (row == 0) current_month = line == std::to_wstring(today.wYear) + L"年" + std::to_wstring(today.wMonth) + L"月";
			if (header_rows() == 1 || row == 0) {
				text({padding, y, rect.right - padding, y + row_height_}, line, font_, primary, header_rows() > 1 ? DT_CENTER : DT_LEFT);
			} else {
				for (int column = 0; column < 7; ++column) {
					std::wstring cell;
					if (row == 1) {
						if (static_cast<size_t>(column * 2) < line.size()) cell = line.substr(column * 2, 1);
					} else if (static_cast<size_t>(column * 3) < line.size()) {
						cell = line.substr(column * 3, 2);
					}
					bool selected = current_month && row > 1 && cell.find_first_not_of(L" ") != std::wstring::npos &&
						std::wcstol(cell.c_str(), nullptr, 10) == today.wDay;
					text({padding + column * cell_width, y, padding + (column + 1) * cell_width, y + row_height_},
						cell, annotation_font_, selected ? primary : secondary, DT_RIGHT);
				}
			}
			y += row_height_;
			++row;
		}
	}
	for (size_t i = 0; i < view_.rows.size(); ++i) {
		const auto &row = view_.rows[i];
		int y = inset_ + static_cast<int>(i + header_rows()) * row_height_;
		auto color = row.selected ? primary : secondary;
		auto number = std::to_wstring(i + 1);
		if (view_.calculating) number = calculation_result ? L"" : (row.selected ? L"›" : L" ");
		text({padding, y, padding + number_width_, y + row_height_},
			 number, annotation_font_, secondary);
		int hint_start = columns ? padding + left_width + scale(12)
								 : rect.right - padding - hint_width;
		int word_right =
			row.hint.empty() ? rect.right - padding : hint_start - scale(12);
		text({calculation_result ? padding : padding + number_width_, y, word_right, y + row_height_},
			 wide(row.text), font_, color);
		auto tab = row.hint.find('\t');
		text({hint_start, y,
			  columns ? hint_start + hint_width : rect.right - padding,
			  y + row_height_},
			 wide(row.hint.substr(0, tab)), annotation_font_,
			 columns ? color : secondary, columns ? DT_LEFT : DT_RIGHT);
		if (tab != std::string::npos)
			text({hint_start + hint_width + scale(12), y, rect.right - padding,
				  y + row_height_},
				 wide(row.hint.substr(tab + 1)), annotation_font_, color);
	}
	if (!view_.notice.empty()) {
		int y = inset_ + static_cast<int>(view_.rows.size() + header_rows()) *
							 row_height_;
		text({padding, y, rect.right - padding, y + row_height_},
			 wide(view_.notice), font_, primary);
	}
	SelectObject(dc, old);
	if (dc != target) {
		BitBlt(target, 0, 0, rect.right, rect.bottom, dc, 0, 0, SRCCOPY);
		SelectObject(buffer, old_bitmap);
	}
	if (bitmap)
		DeleteObject(bitmap);
	if (buffer)
		DeleteDC(buffer);
	EndPaint(window_, &state);
}
void CandidateWindow::menu(POINT point) {
	POINT local = point;
	ScreenToClient(window_, &local);
	int row = (local.y - inset_) / row_height_ - header_rows();
	if (local.y < inset_)
		row = -1;
	auto popup = CreatePopupMenu();
	bool can_delete = delete_word && view_.deletion_allowed && row >= 0 &&
					  static_cast<size_t>(row) < view_.rows.size();
	std::u16string word;
	std::string code;
	if (can_delete) {
		word = view_.rows[static_cast<size_t>(row)].text;
		if (view_.mode == Mode::Wubi)
			code = to_utf8(view_.composition) +
				   view_.rows[static_cast<size_t>(row)].hint;
	}
	if (can_delete) {
		AppendMenuW(popup, MF_STRING, 1, L"删除此词条");
		if (view_.mode == Mode::Wubi)
			AppendMenuW(popup, MF_STRING, 2, L"删除五笔编码");
		AppendMenuW(popup, MF_SEPARATOR, 0, nullptr);
	}
	AppendMenuW(popup, MF_STRING, 3, L"重新加载词库");
	AppendMenuW(popup, MF_STRING, 4, L"打开用户词库目录");
	int command =
		TrackPopupMenuEx(popup, TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTBUTTON,
						 point.x, point.y, window_, nullptr);
	DestroyMenu(popup);
	if ((command == 1 || command == 2) && can_delete && delete_word) {
		auto action = delete_word;
		action(word, command == 2 ? code : "");
	}
	if (command == 3 && reload) {
		auto action = reload;
		action();
	}
	if (command == 4 && open_directory) {
		auto action = open_directory;
		action();
	}
}
} // namespace taosu::win
