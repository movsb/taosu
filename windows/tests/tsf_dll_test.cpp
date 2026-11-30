#include "com_ptr.h"
#include "display_attribute.h"
#include <cstdlib>
#include <iostream>
using namespace taosu::win;
#define CHECK(x)                                                               \
	do {                                                                       \
		if (!(x)) {                                                            \
			std::cerr << "TSF DLL check failed at " << __LINE__ << '\n';       \
			std::exit(1);                                                      \
		}                                                                      \
	} while (false)
int wmain(int argc, wchar_t **argv) {
	CHECK(argc == 2);
	auto library = LoadLibraryW(argv[1]);
	CHECK(library);
	auto factory_function =
		reinterpret_cast<HRESULT(WINAPI *)(REFCLSID, REFIID, void **)>(
			GetProcAddress(library, "DllGetClassObject"));
	auto can_unload = reinterpret_cast<HRESULT(WINAPI *)()>(
		GetProcAddress(library, "DllCanUnloadNow"));
	CHECK(factory_function && can_unload);
	CHECK(can_unload() == S_OK);
	{
		ComPtr<IClassFactory> factory;
		CHECK(SUCCEEDED(
			factory_function(service_id, IID_PPV_ARGS(factory.put()))));
		CHECK(can_unload() == S_FALSE);
		ComPtr<ITfDisplayAttributeProvider> provider;
		CHECK(SUCCEEDED(
			factory->CreateInstance(nullptr, IID_PPV_ARGS(provider.put()))));
		ComPtr<ITfTextLayoutSink> layout;
		CHECK(SUCCEEDED(provider.as(layout)));
		CHECK(layout->OnLayoutChange(nullptr, TF_LC_CHANGE, nullptr) == S_OK);
		ComPtr<ITfDisplayAttributeInfo> info;
		CHECK(SUCCEEDED(
			provider->GetDisplayAttributeInfo(input_attribute_id, info.put())));
		TF_DISPLAYATTRIBUTE attribute{};
		CHECK(SUCCEEDED(info->GetAttributeInfo(&attribute)) &&
			  attribute.lsStyle == TF_LS_SOLID &&
			  attribute.bAttr == TF_ATTR_INPUT);
		GUID guid{};
		CHECK(SUCCEEDED(info->GetGUID(&guid)) && guid == input_attribute_id);
		ComPtr<IEnumTfDisplayAttributeInfo> enumeration;
		CHECK(SUCCEEDED(provider->EnumDisplayAttributeInfo(enumeration.put())));
		ULONG fetched = 0;
		ComPtr<ITfDisplayAttributeInfo> item;
		CHECK(enumeration->Next(1, item.put(), &fetched) == S_OK &&
			  fetched == 1);
		CHECK(enumeration->Next(1, item.put(), &fetched) == S_FALSE &&
			  fetched == 0);
		CHECK(enumeration->Reset() == S_OK);
		ComPtr<IEnumTfDisplayAttributeInfo> clone;
		CHECK(enumeration->Clone(clone.put()) == S_OK);
		CHECK(clone->Skip(1) == S_OK && clone->Skip(1) == S_FALSE);
		CHECK(enumeration->Next(1, item.put(), nullptr) == S_OK);
	}
	CHECK(can_unload() == S_OK);
	CHECK(FreeLibrary(library));
	return 0;
}
