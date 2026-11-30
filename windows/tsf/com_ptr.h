#pragma once
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <unknwn.h>
#include <utility>
namespace taosu::win {
template <class T> class ComPtr {
  public:
	ComPtr() = default;
	explicit ComPtr(T *value) : value_(value) {
		if (value_)
			value_->AddRef();
	}
	ComPtr(const ComPtr &other) : ComPtr(other.value_) {}
	ComPtr(ComPtr &&other) noexcept
		: value_(std::exchange(other.value_, nullptr)) {}
	~ComPtr() { reset(); }
	ComPtr &operator=(ComPtr other) noexcept {
		std::swap(value_, other.value_);
		return *this;
	}
	void reset() {
		if (auto old = std::exchange(value_, nullptr))
			old->Release();
	}
	T *get() const { return value_; }
	T *operator->() const { return value_; }
	explicit operator bool() const { return value_ != nullptr; }
	T **put() {
		reset();
		return &value_;
	}
	template <class U> HRESULT as(ComPtr<U> &result) const {
		return value_
				   ? value_->QueryInterface(
						 __uuidof(U), reinterpret_cast<void **>(result.put()))
				   : E_POINTER;
	}

  private:
	T *value_ = nullptr;
};
} // namespace taosu::win
