#pragma once
#include "module.h"
#include "candidate_view.h"
#include <functional>
#include <memory>
namespace taosu::win {
class CandidateWindow : public std::enable_shared_from_this<CandidateWindow> {
  public:
	~CandidateWindow();
	bool create(std::function<void()> tick);
	void update(CandidateView view, RECT caret);
	void hide();
	void disconnect();
	HWND handle() const { return window_; }
	std::function<void(std::u16string, std::string)> delete_word;
	std::function<void()> reload;
	std::function<void()> open_directory;

  private:
	std::wstring class_name_;
	HWND window_ = nullptr;
	HFONT font_ = nullptr, annotation_font_ = nullptr;
	UINT dpi_ = 0;
	int row_height_ = 20, inset_ = 4, number_width_ = 0;
	int scale(int value) const;
	int header_rows() const;
	void update_fonts();
	CandidateView view_;
	ULONGLONG hint_deadline_ = 0;
	std::string expired_hint_;
	std::function<void()> tick_;
	static LRESULT CALLBACK procedure(HWND, UINT, WPARAM, LPARAM);
	LRESULT message(UINT, WPARAM, LPARAM);
	void paint();
	void menu(POINT point);
};
} // namespace taosu::win
