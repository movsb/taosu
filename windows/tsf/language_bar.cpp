#include "language_bar.h"
#include "resources.h"
#include <cwchar>
#include <olectl.h>
namespace taosu::win {
namespace {
constexpr GUID item_id = {0xc22a6027,
						  0x818d,
						  0x4783,
						  {0xa0, 0x80, 0xa4, 0xc3, 0x21, 0xf0, 0x74, 0xc4}};
}
std::wstring LanguageBar::label() const {
	return mode_ == Mode::English  ? L"英"
		   : mode_ == Mode::Pinyin ? L"拼"
								   : L"五";
}
void LanguageBar::set_mode(Mode mode) {
	if (mode_ == mode)
		return;
	mode_ = mode;
	auto sink = sink_;
	if (sink)
		sink->OnUpdate(TF_LBI_TEXT | TF_LBI_TOOLTIP);
}
void LanguageBar::disconnect() {
	reload = {};
	open_directory = {};
	rebuild = {};
	sink_.reset();
}
HRESULT LanguageBar::QueryInterface(REFIID iid, void **result) {
	if (!result)
		return E_POINTER;
	*result = nullptr;
	if (iid == IID_IUnknown || iid == IID_ITfLangBarItem ||
		iid == IID_ITfLangBarItemButton)
		*result = static_cast<ITfLangBarItemButton *>(this);
	else if (iid == IID_ITfSource)
		*result = static_cast<ITfSource *>(this);
	if (!*result)
		return E_NOINTERFACE;
	AddRef();
	return S_OK;
}
HRESULT LanguageBar::GetInfo(TF_LANGBARITEMINFO *info) {
	if (!info)
		return E_POINTER;
	*info = {};
	info->clsidService = service_id;
	info->guidItem = item_id;
	info->dwStyle = TF_LBI_STYLE_BTN_MENU;
	wcscpy_s(info->szDescription, L"桃酥输入法");
	return S_OK;
}
HRESULT LanguageBar::GetStatus(DWORD *status) {
	if (!status)
		return E_POINTER;
	*status = status_;
	return S_OK;
}
HRESULT LanguageBar::Show(BOOL show) {
	status_ = show ? 0 : TF_LBI_STATUS_HIDDEN;
	auto sink = sink_;
	if (sink)
		sink->OnUpdate(TF_LBI_STATUS);
	return S_OK;
}
HRESULT LanguageBar::GetTooltipString(BSTR *text) {
	if (!text)
		return E_POINTER;
	auto value = L"桃酥 · " + label();
	*text = SysAllocString(value.c_str());
	return *text ? S_OK : E_OUTOFMEMORY;
}
HRESULT LanguageBar::GetText(BSTR *text) {
	if (!text)
		return E_POINTER;
	*text = SysAllocString(label().c_str());
	return *text ? S_OK : E_OUTOFMEMORY;
}
HRESULT LanguageBar::GetIcon(HICON *icon) {
	if (!icon)
		return E_POINTER;
	*icon = static_cast<HICON>(LoadImageW(module, MAKEINTRESOURCEW(IDI_TAOSU),
		IMAGE_ICON, GetSystemMetrics(SM_CXSMICON), GetSystemMetrics(SM_CYSMICON), 0));
	return *icon ? S_OK : E_FAIL;
}
HRESULT LanguageBar::InitMenu(ITfMenu *menu) {
	if (!menu)
		return E_POINTER;
	auto current = L"当前模式：" + label();
	auto status = menu->AddMenuItem(
		0, TF_LBMENUF_GRAYED, nullptr, nullptr, current.c_str(),
		static_cast<ULONG>(current.size()), nullptr);
	if (SUCCEEDED(status))
		status = menu->AddMenuItem(1, 0, nullptr, nullptr, L"重新加载词库", 6,
								   nullptr);
	if (SUCCEEDED(status))
		status = menu->AddMenuItem(2, 0, nullptr, nullptr, L"打开用户词库目录",
								   8, nullptr);
	if (SUCCEEDED(status) && rebuild)
		status = menu->AddMenuItem(3, 0, nullptr, nullptr,
								   L"重新构建并加载输入法", 10, nullptr);
	return status;
}
HRESULT LanguageBar::OnMenuSelect(UINT command) {
	try {
		if (command == 1 && reload) {
			auto action = reload;
			action();
		}
		if (command == 2 && open_directory) {
			auto action = open_directory;
			action();
		}
		if (command == 3 && rebuild) {
			auto action = rebuild;
			action();
		}
		return S_OK;
	} catch (...) {
		return E_FAIL;
	}
}
HRESULT LanguageBar::AdviseSink(REFIID iid, IUnknown *sink, DWORD *cookie) {
	if (!sink || !cookie)
		return E_POINTER;
	*cookie = TF_INVALID_COOKIE;
	if (iid != IID_ITfLangBarItemSink)
		return CONNECT_E_CANNOTCONNECT;
	if (sink_)
		return CONNECT_E_ADVISELIMIT;
	auto status = sink->QueryInterface(IID_PPV_ARGS(sink_.put()));
	if (SUCCEEDED(status))
		*cookie = 1;
	return status;
}
HRESULT LanguageBar::UnadviseSink(DWORD cookie) {
	if (cookie != 1 || !sink_)
		return CONNECT_E_NOCONNECTION;
	sink_.reset();
	return S_OK;
}
} // namespace taosu::win
