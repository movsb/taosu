#include "module.h"
#include "com_ptr.h"
#include <new>
#include <shlobj.h>
#include <stdexcept>
namespace taosu::win {
HINSTANCE module = nullptr;
std::atomic<long> objects{0};
std::filesystem::path module_directory() {
	std::wstring buffer(32768, L'\0');
	DWORD count = GetModuleFileNameW(module, buffer.data(),
									 static_cast<DWORD>(buffer.size()));
	if (!count || count >= buffer.size())
		throw std::runtime_error("无法定位输入法目录");
	buffer.resize(count);
	return std::filesystem::path(buffer).parent_path();
}
std::filesystem::path user_directory() {
	PWSTR path = nullptr;
	if (FAILED(
			SHGetKnownFolderPath(FOLDERID_RoamingAppData, 0, nullptr, &path)))
		throw std::runtime_error("无法定位用户目录");
	std::filesystem::path result(path);
	CoTaskMemFree(path);
	return result / L"Taosu";
}
class Factory final : public IClassFactory {
	ModuleLifetime lifetime_;
	std::atomic<ULONG> refs_{1};

  public:
	Factory() = default;
	~Factory() = default;
	HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid,
											 void **result) override {
		if (!result)
			return E_POINTER;
		*result = nullptr;
		if (iid == IID_IUnknown || iid == IID_IClassFactory) {
			*result = static_cast<IClassFactory *>(this);
			AddRef();
			return S_OK;
		}
		return E_NOINTERFACE;
	}
	ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
	ULONG STDMETHODCALLTYPE Release() override {
		auto count = --refs_;
		if (!count)
			delete this;
		return count;
	}
	HRESULT STDMETHODCALLTYPE CreateInstance(IUnknown *outer, REFIID iid,
											 void **result) override {
		if (outer)
			return CLASS_E_NOAGGREGATION;
		return create_text_service(iid, result);
	}
	HRESULT STDMETHODCALLTYPE LockServer(BOOL lock) override {
		if (lock)
			++objects;
		else
			--objects;
		return S_OK;
	}
};
} // namespace taosu::win
extern "C" BOOL WINAPI DllMain(HINSTANCE instance, DWORD reason, LPVOID) {
	if (reason == DLL_PROCESS_ATTACH) {
		taosu::win::module = instance;
		DisableThreadLibraryCalls(instance);
	}
	return TRUE;
}
extern "C" HRESULT WINAPI DllCanUnloadNow() {
	return taosu::win::objects.load() == 0 ? S_OK : S_FALSE;
}
extern "C" HRESULT WINAPI DllGetClassObject(REFCLSID clsid, REFIID iid,
											void **result) {
	if (!result)
		return E_POINTER;
	*result = nullptr;
	if (clsid != taosu::win::service_id)
		return CLASS_E_CLASSNOTAVAILABLE;
	auto factory = new (std::nothrow) taosu::win::Factory;
	if (!factory)
		return E_OUTOFMEMORY;
	auto status = factory->QueryInterface(iid, result);
	factory->Release();
	return status;
}
extern "C" HRESULT WINAPI DllRegisterServer() {
	try {
		return taosu::win::register_service();
	} catch (...) {
		return E_FAIL;
	}
}
extern "C" HRESULT WINAPI DllUnregisterServer() {
	try {
		return taosu::win::unregister_service();
	} catch (...) {
		return E_FAIL;
	}
}
