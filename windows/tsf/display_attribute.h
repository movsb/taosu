#pragma once
#include "module.h"
namespace taosu::win {
inline constexpr GUID input_attribute_id = {
	0x61d49da7,
	0x4e30,
	0x44b9,
	{0x90, 0x17, 0xc7, 0x9b, 0x12, 0xa3, 0x86, 0x31}};
HRESULT create_attribute_info(ITfDisplayAttributeInfo **result);
HRESULT create_attribute_enumerator(IEnumTfDisplayAttributeInfo **result);
HRESULT set_input_attribute(ITfContext *context, TfEditCookie cookie,
							ITfRange *range, bool clear = false);
} // namespace taosu::win
