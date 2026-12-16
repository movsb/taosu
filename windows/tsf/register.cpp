#include "com_ptr.h"
#include "module.h"
#include "resources.h"
#include <string>
namespace taosu::win {
namespace {
// GUID_TFCAT_TIPCAP_SYSTRAYSUPPORT; also available with older MinGW libraries.
constexpr GUID systray_support = {0x25504fb4, 0x7bab, 0x4bc1,
	{0x9c, 0x69, 0xcf, 0x81, 0x89, 0x0f, 0x0e, 0xf5}};
std::wstring class_key() {
	wchar_t guid[40];
	StringFromGUID2(service_id, guid, 40);
	return std::wstring(L"Software\\Classes\\CLSID\\") + guid;
}
struct Apartment {
	HRESULT status = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
	~Apartment() {
		if (SUCCEEDED(status))
			CoUninitialize();
	}
};
} // namespace
HRESULT register_service() {
	Apartment apartment;
	if (FAILED(apartment.status) && apartment.status != RPC_E_CHANGED_MODE)
		return apartment.status;
	auto library = (module_directory() / L"Taosu.dll").wstring();
	HKEY key = nullptr;
	auto error = RegCreateKeyExW(HKEY_CURRENT_USER,
								 (class_key() + L"\\InprocServer32").c_str(), 0,
								 nullptr, 0, KEY_WRITE, nullptr, &key, nullptr);
	if (error != ERROR_SUCCESS)
		return HRESULT_FROM_WIN32(error);
	auto set = [&](const wchar_t *name, const std::wstring &value) {
		return RegSetValueExW(
			key, name, 0, REG_SZ, reinterpret_cast<const BYTE *>(value.c_str()),
			static_cast<DWORD>((value.size() + 1) * sizeof(wchar_t)));
	};
	error = set(nullptr, library);
	if (error == ERROR_SUCCESS)
		error = set(L"ThreadingModel", L"Apartment");
	RegCloseKey(key);
	if (error != ERROR_SUCCESS) {
		RegDeleteTreeW(HKEY_CURRENT_USER, class_key().c_str());
		return HRESULT_FROM_WIN32(error);
	}
	ComPtr<ITfInputProcessorProfiles> profiles;
	HRESULT status =
		CoCreateInstance(CLSID_TF_InputProcessorProfiles, nullptr,
						 CLSCTX_INPROC_SERVER, IID_PPV_ARGS(profiles.put()));
	if (SUCCEEDED(status))
		status = profiles->Register(service_id);
	if (SUCCEEDED(status))
		status = profiles->AddLanguageProfile(
			service_id, language_id, profile_id, L"桃酥", 2, library.c_str(),
			static_cast<ULONG>(library.size()), static_cast<ULONG>(-IDI_TAOSU));
	ComPtr<ITfCategoryMgr> categories;
	if (SUCCEEDED(status))
		status = CoCreateInstance(CLSID_TF_CategoryMgr, nullptr,
								  CLSCTX_INPROC_SERVER,
								  IID_PPV_ARGS(categories.put()));
	if (SUCCEEDED(status))
		status = categories->RegisterCategory(
			service_id, GUID_TFCAT_TIP_KEYBOARD, service_id);
	if (SUCCEEDED(status))
		status = categories->RegisterCategory(
			service_id, GUID_TFCAT_DISPLAYATTRIBUTEPROVIDER, service_id);
	if (SUCCEEDED(status))
		status = categories->RegisterCategory(
			service_id, systray_support, service_id);
	if (SUCCEEDED(status))
		status = profiles->EnableLanguageProfile(service_id, language_id,
												 profile_id, TRUE);
	if (FAILED(status)) {
		unregister_service();
		return status;
	}
	return S_OK;
}
HRESULT unregister_service() {
	Apartment apartment;
	if (FAILED(apartment.status) && apartment.status != RPC_E_CHANGED_MODE)
		return apartment.status;
	ComPtr<ITfCategoryMgr> categories;
	if (SUCCEEDED(CoCreateInstance(CLSID_TF_CategoryMgr, nullptr,
								   CLSCTX_INPROC_SERVER,
								   IID_PPV_ARGS(categories.put())))) {
		categories->UnregisterCategory(service_id, GUID_TFCAT_TIP_KEYBOARD,
									   service_id);
		categories->UnregisterCategory(
			service_id, GUID_TFCAT_DISPLAYATTRIBUTEPROVIDER, service_id);
		categories->UnregisterCategory(
			service_id, systray_support, service_id);
	}
	ComPtr<ITfInputProcessorProfiles> profiles;
	HRESULT status =
		CoCreateInstance(CLSID_TF_InputProcessorProfiles, nullptr,
						 CLSCTX_INPROC_SERVER, IID_PPV_ARGS(profiles.put()));
	if (FAILED(status))
		return status;
	status = profiles->Unregister(service_id);
	if (FAILED(status))
		return status;
	auto error = RegDeleteTreeW(HKEY_CURRENT_USER, class_key().c_str());
	return error == ERROR_SUCCESS || error == ERROR_FILE_NOT_FOUND
			   ? S_OK
			   : HRESULT_FROM_WIN32(error);
}
} // namespace taosu::win
