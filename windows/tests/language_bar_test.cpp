#include "language_bar.h"
#include <cstdlib>
#include <iostream>
#include <vector>
namespace taosu::win {
HINSTANCE module = nullptr;
std::atomic<long> objects{0};
} // namespace taosu::win
using namespace taosu;
using namespace taosu::win;
#define CHECK(x)                                                               \
	do {                                                                       \
		if (!(x)) {                                                            \
			std::cerr << "language bar check failed at " << __LINE__ << '\n';  \
			std::exit(1);                                                      \
		}                                                                      \
	} while (false)
class Sink : public ITfLangBarItemSink {
  public:
	ULONG refs = 1;
	DWORD updates = 0;
	HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid,
											 void **result) override {
		if (!result)
			return E_POINTER;
		*result = nullptr;
		if (iid != IID_IUnknown && iid != IID_ITfLangBarItemSink)
			return E_NOINTERFACE;
		*result = static_cast<ITfLangBarItemSink *>(this);
		AddRef();
		return S_OK;
	}
	ULONG STDMETHODCALLTYPE AddRef() override { return ++refs; }
	ULONG STDMETHODCALLTYPE Release() override { return --refs; }
	HRESULT STDMETHODCALLTYPE OnUpdate(DWORD flags) override {
		updates |= flags;
		return S_OK;
	}
};
class Menu : public ITfMenu {
  public:
	std::vector<std::wstring> labels;
	HRESULT STDMETHODCALLTYPE QueryInterface(REFIID, void **) override {
		return E_NOINTERFACE;
	}
	ULONG STDMETHODCALLTYPE AddRef() override { return 1; }
	ULONG STDMETHODCALLTYPE Release() override { return 1; }
	HRESULT STDMETHODCALLTYPE AddMenuItem(UINT, DWORD, HBITMAP, HBITMAP,
										  const WCHAR *text, ULONG count,
										  ITfMenu **submenu) override {
		if (submenu)
			*submenu = nullptr;
		labels.emplace_back(text, count);
		return S_OK;
	}
};
int main() {
	module = GetModuleHandleW(nullptr);
	auto bar = new LanguageBar;
	HICON icon = nullptr;
	CHECK(SUCCEEDED(bar->GetIcon(&icon)) && icon);
	DestroyIcon(icon);
	Sink sink;
	DWORD cookie = TF_INVALID_COOKIE;
	CHECK(SUCCEEDED(bar->AdviseSink(IID_ITfLangBarItemSink, &sink, &cookie)) &&
		  sink.refs == 2);
	bar->set_mode(Mode::Pinyin);
	CHECK((sink.updates & TF_LBI_TEXT) != 0);
	BSTR text = nullptr;
	CHECK(SUCCEEDED(bar->GetText(&text)) && std::wstring(text) == L"拼");
	SysFreeString(text);
	Menu menu;
	CHECK(SUCCEEDED(bar->InitMenu(&menu)) && menu.labels.size() == 3);
	bar->rebuild = [] {};
	Menu development_menu;
	CHECK(SUCCEEDED(bar->InitMenu(&development_menu)) &&
		  development_menu.labels.size() == 4);
	CHECK(development_menu.labels[3] == L"重新构建并加载输入法");
	CHECK(menu.labels[1] == L"重新加载词库" &&
		  menu.labels[2] == L"打开用户词库目录");
	bool reloaded = false;
	bar->reload = [&] { reloaded = true; };
	CHECK(SUCCEEDED(bar->OnMenuSelect(1)) && reloaded);
	CHECK(SUCCEEDED(bar->Show(FALSE)));
	DWORD status = 0;
	CHECK(SUCCEEDED(bar->GetStatus(&status)) && status == TF_LBI_STATUS_HIDDEN);
	CHECK(SUCCEEDED(bar->UnadviseSink(cookie)) && sink.refs == 1);
	CHECK(FAILED(bar->UnadviseSink(cookie)));
	bar->disconnect();
	reloaded = false;
	CHECK(SUCCEEDED(bar->OnMenuSelect(1)) && !reloaded);
	CHECK(bar->Release() == 0 && objects == 0);
	return 0;
}
