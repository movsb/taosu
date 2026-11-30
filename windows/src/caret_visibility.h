#pragma once
#include <cstdint>
#include <optional>
namespace taosu {
// Layout can briefly be unavailable after a browser composition edit. Retain
// only this context's last valid position, and bound both retention and
// retries.
class CaretVisibility {
  public:
	enum class Sample { Visible, Hidden, Pending };
	void update(Sample sample, uint64_t now) {
		if (sample == Sample::Pending) {
			if (!pending_since_)
				pending_since_ = now;
		} else {
			pending_since_.reset();
			valid_ = sample == Sample::Visible;
		}
	}
	bool visible(uint64_t now) const {
		return valid_ && (!pending_since_ || now - *pending_since_ < 200);
	}
	bool retry(uint64_t now) const {
		return pending_since_ && now - *pending_since_ < 500;
	}
	void reset() {
		valid_ = false;
		pending_since_.reset();
	}

  private:
	bool valid_ = false;
	std::optional<uint64_t> pending_since_;
};
} // namespace taosu
