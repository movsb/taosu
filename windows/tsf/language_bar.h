#pragma once
#include "com_ptr.h"
#include "input_engine.h"
#include "module.h"
#include <ctfutb.h>
#include <functional>
namespace taosu::win {
class LanguageBar final : public ITfLangBarItemButton, public ITfSource {
	ModuleLifetime lifetime_;
	std::atomic<ULONG> refs_{1};
	ComPtr<ITfLangBarItemSink> sink_;
	DWORD status_ = 0;
	Mode mode_ = Mode::Wubi;
	std::wstring label() const;

  public:
	std::function<void()> reload, open_directory, rebuild;
	void set_mode(Mode mode);
	void disconnect();
	HRESULT STDMETHODCALLTYPE QueryInterface(REFIID, void **) override;
	ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
	ULONG STDMETHODCALLTYPE Release() override {
		auto count = --refs_;
		if (!count)
			delete this;
		return count;
	}
	HRESULT STDMETHODCALLTYPE GetInfo(TF_LANGBARITEMINFO *) override;
	HRESULT STDMETHODCALLTYPE GetStatus(DWORD *) override;
	HRESULT STDMETHODCALLTYPE Show(BOOL) override;
	HRESULT STDMETHODCALLTYPE GetTooltipString(BSTR *) override;
	HRESULT STDMETHODCALLTYPE OnClick(TfLBIClick, POINT,
									  const RECT *) override {
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE InitMenu(ITfMenu *) override;
	HRESULT STDMETHODCALLTYPE OnMenuSelect(UINT) override;
	HRESULT STDMETHODCALLTYPE GetIcon(HICON *) override;
	HRESULT STDMETHODCALLTYPE GetText(BSTR *) override;
	HRESULT STDMETHODCALLTYPE AdviseSink(REFIID, IUnknown *, DWORD *) override;
	HRESULT STDMETHODCALLTYPE UnadviseSink(DWORD) override;
};
} // namespace taosu::win
