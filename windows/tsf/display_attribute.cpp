#include "display_attribute.h"
#include "com_ptr.h"
#include <new>
namespace taosu::win {
namespace {
class AttributeInfo final : public ITfDisplayAttributeInfo {
	ModuleLifetime lifetime_;
	std::atomic<ULONG> refs_{1};

  public:
	HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid,
											 void **result) override {
		if (!result)
			return E_POINTER;
		*result = nullptr;
		if (iid != IID_IUnknown && iid != IID_ITfDisplayAttributeInfo)
			return E_NOINTERFACE;
		*result = static_cast<ITfDisplayAttributeInfo *>(this);
		AddRef();
		return S_OK;
	}
	ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
	ULONG STDMETHODCALLTYPE Release() override {
		auto count = --refs_;
		if (!count)
			delete this;
		return count;
	}
	HRESULT STDMETHODCALLTYPE GetGUID(GUID *result) override {
		if (!result)
			return E_POINTER;
		*result = input_attribute_id;
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE GetDescription(BSTR *result) override {
		if (!result)
			return E_POINTER;
		*result = SysAllocString(L"桃酥预编辑文本");
		return *result ? S_OK : E_OUTOFMEMORY;
	}
	HRESULT STDMETHODCALLTYPE
	GetAttributeInfo(TF_DISPLAYATTRIBUTE *result) override {
		if (!result)
			return E_POINTER;
		*result = {};
		result->crText.type = TF_CT_NONE;
		result->crBk.type = TF_CT_NONE;
		result->lsStyle = TF_LS_SOLID;
		result->fBoldLine = FALSE;
		result->crLine.type = TF_CT_SYSCOLOR;
		result->crLine.nIndex = COLOR_WINDOWTEXT;
		result->bAttr = TF_ATTR_INPUT;
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE
	SetAttributeInfo(const TF_DISPLAYATTRIBUTE *) override {
		return E_NOTIMPL;
	}
	HRESULT STDMETHODCALLTYPE Reset() override { return S_OK; }
};
class AttributeEnumerator final : public IEnumTfDisplayAttributeInfo {
	ModuleLifetime lifetime_;
	std::atomic<ULONG> refs_{1};
	bool consumed_ = false;

  public:
	explicit AttributeEnumerator(bool consumed = false) : consumed_(consumed) {}
	HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid,
											 void **result) override {
		if (!result)
			return E_POINTER;
		*result = nullptr;
		if (iid != IID_IUnknown && iid != IID_IEnumTfDisplayAttributeInfo)
			return E_NOINTERFACE;
		*result = static_cast<IEnumTfDisplayAttributeInfo *>(this);
		AddRef();
		return S_OK;
	}
	ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
	ULONG STDMETHODCALLTYPE Release() override {
		auto count = --refs_;
		if (!count)
			delete this;
		return count;
	}
	HRESULT STDMETHODCALLTYPE
	Clone(IEnumTfDisplayAttributeInfo **result) override {
		if (!result)
			return E_POINTER;
		*result = new (std::nothrow) AttributeEnumerator(consumed_);
		return *result ? S_OK : E_OUTOFMEMORY;
	}
	HRESULT STDMETHODCALLTYPE Next(ULONG count,
								   ITfDisplayAttributeInfo **result,
								   ULONG *fetched) override {
		if (fetched)
			*fetched = 0;
		if (!result || (!fetched && count != 1))
			return E_POINTER;
		if (!count)
			return S_OK;
		result[0] = nullptr;
		if (consumed_)
			return S_FALSE;
		auto status = create_attribute_info(result);
		if (FAILED(status))
			return status;
		consumed_ = true;
		if (fetched)
			*fetched = 1;
		return count == 1 ? S_OK : S_FALSE;
	}
	HRESULT STDMETHODCALLTYPE Reset() override {
		consumed_ = false;
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE Skip(ULONG count) override {
		if (!count)
			return S_OK;
		if (consumed_)
			return S_FALSE;
		consumed_ = true;
		return count == 1 ? S_OK : S_FALSE;
	}
};
} // namespace
HRESULT create_attribute_info(ITfDisplayAttributeInfo **result) {
	if (!result)
		return E_POINTER;
	*result = new (std::nothrow) AttributeInfo;
	return *result ? S_OK : E_OUTOFMEMORY;
}
HRESULT create_attribute_enumerator(IEnumTfDisplayAttributeInfo **result) {
	if (!result)
		return E_POINTER;
	*result = new (std::nothrow) AttributeEnumerator;
	return *result ? S_OK : E_OUTOFMEMORY;
}
HRESULT set_input_attribute(ITfContext *context, TfEditCookie cookie,
							ITfRange *range, bool clear) {
	ComPtr<ITfProperty> property;
	auto status = context->GetProperty(GUID_PROP_ATTRIBUTE, property.put());
	if (FAILED(status))
		return status;
	if (clear)
		return property->Clear(cookie, range);
	ComPtr<ITfCategoryMgr> categories;
	status =
		CoCreateInstance(CLSID_TF_CategoryMgr, nullptr, CLSCTX_INPROC_SERVER,
						 IID_PPV_ARGS(categories.put()));
	if (FAILED(status))
		return status;
	TfGuidAtom atom = TF_INVALID_GUIDATOM;
	status = categories->RegisterGUID(input_attribute_id, &atom);
	if (FAILED(status))
		return status;
	VARIANT value;
	VariantInit(&value);
	value.vt = VT_I4;
	value.lVal = static_cast<LONG>(atom);
	return property->SetValue(cookie, range, &value);
}
} // namespace taosu::win
