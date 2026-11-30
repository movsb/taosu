#pragma once
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <atomic>
#include <filesystem>
#include <msctf.h>
#include <windows.h>
namespace taosu::win {
inline constexpr CLSID service_id = {
	0x8cad2d91,
	0x42dc,
	0x4ba2,
	{0x8e, 0xc9, 0x0a, 0x76, 0x30, 0x0f, 0x57, 0x72}};
inline constexpr GUID profile_id = {
	0xcaf814bf,
	0x6617,
	0x454b,
	{0x9b, 0xa2, 0x71, 0x70, 0x51, 0x64, 0xf4, 0x35}};
inline constexpr LANGID language_id = 0x0804;
extern HINSTANCE module;
extern std::atomic<long> objects;
struct ModuleLifetime {
	ModuleLifetime() { ++objects; }
	~ModuleLifetime() { --objects; }
};
std::filesystem::path module_directory();
std::filesystem::path user_directory();
HRESULT create_text_service(REFIID iid, void **result);
HRESULT register_service();
HRESULT unregister_service();
} // namespace taosu::win
