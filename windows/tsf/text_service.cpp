#include "candidate_window.h"
#include "caret_visibility.h"
#include "com_ptr.h"
#include "display_attribute.h"
#include "file_io.h"
#include "json.h"
#include "key_tracker.h"
#include "language_bar.h"
#include "module.h"
#include "remote_session.h"
#include <functional>
#include <memory>
#include <new>
#include <optional>
#include <shellapi.h>
#include <stdexcept>
namespace taosu::win {
namespace {
class EditSession final : public ITfEditSession {
	ModuleLifetime lifetime_;
	std::atomic<ULONG> refs_{1};
	std::function<HRESULT(TfEditCookie)> action_;

  public:
	explicit EditSession(std::function<HRESULT(TfEditCookie)> action)
		: action_(std::move(action)) {}
	~EditSession() = default;
	HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid,
											 void **result) override {
		if (!result)
			return E_POINTER;
		*result = nullptr;
		if (iid == IID_IUnknown || iid == IID_ITfEditSession) {
			*result = static_cast<ITfEditSession *>(this);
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
	HRESULT STDMETHODCALLTYPE DoEditSession(TfEditCookie cookie) override {
		try {
			return action_(cookie);
		} catch (...) {
			return E_FAIL;
		}
	}
};
struct ContextState {
	ComPtr<ITfContext> context;
	ComPtr<ITfComposition> composition;
	std::unique_ptr<RemoteSession> session;
	RECT caret{0, 0, 1, 24};
	uint64_t generation = 0;
	DWORD layout_sink = TF_INVALID_COOKIE;
	bool layout_pending = false;
	CaretVisibility caret_visibility;
	void unadvise_layout() {
		if (layout_sink == TF_INVALID_COOKIE)
			return;
		auto cookie = layout_sink;
		layout_sink = TF_INVALID_COOKIE;
		ComPtr<ITfSource> source;
		if (SUCCEEDED(context.as(source)))
			source->UnadviseSink(cookie);
	}
	~ContextState() { unadvise_layout(); }
};
std::wstring wide(const std::u16string &text) {
	return {text.begin(), text.end()};
}
bool compartment(ITfContext *context, REFGUID key) {
	ComPtr<ITfCompartmentMgr> manager;
	if (FAILED(context->QueryInterface(IID_PPV_ARGS(manager.put()))))
		return false;
	ComPtr<ITfCompartment> value;
	if (FAILED(manager->GetCompartment(key, value.put())))
		return false;
	VARIANT result;
	VariantInit(&result);
	bool disabled = SUCCEEDED(value->GetValue(&result)) && result.vt == VT_I4 &&
					result.lVal != 0;
	VariantClear(&result);
	return disabled;
}
bool enabled(ITfContext *context) {
	return context &&
		   !compartment(context, GUID_COMPARTMENT_KEYBOARD_DISABLED) &&
		   !compartment(context, GUID_COMPARTMENT_EMPTYCONTEXT);
}
std::optional<KeyTracker::Modifier> modifier(WPARAM key, LPARAM flags) {
	if (key == VK_SHIFT)
		key = MapVirtualKeyW((static_cast<UINT>(flags) >> 16) & 0xff,
							 MAPVK_VSC_TO_VK_EX);
	if (key == VK_LSHIFT)
		return KeyTracker::Modifier::LeftShift;
	if (key == VK_RSHIFT)
		return KeyTracker::Modifier::RightShift;
	if (key == VK_CONTROL || key == VK_LCONTROL || key == VK_RCONTROL ||
		key == VK_MENU || key == VK_LMENU || key == VK_RMENU ||
		key == VK_LWIN || key == VK_RWIN)
		return KeyTracker::Modifier::Other;
	return {};
}
Event translate(WPARAM key, LPARAM flags) {
	Event event;
	event.key = Key::Other;
	event.shortcut =
		(GetKeyState(VK_CONTROL) & 0x8000) || (GetKeyState(VK_MENU) & 0x8000) ||
		(GetKeyState(VK_LWIN) & 0x8000) || (GetKeyState(VK_RWIN) & 0x8000);
	event.caps_lock = (GetKeyState(VK_CAPITAL) & 1) != 0;
	switch (key) {
	case VK_SPACE:
		event.key = Key::Space;
		break;
	case VK_RETURN:
		event.key = Key::Enter;
		break;
	case VK_ESCAPE:
		event.key = Key::Escape;
		break;
	case VK_BACK:
		event.key = Key::Backspace;
		break;
	case VK_UP:
		event.key = Key::Up;
		break;
	case VK_DOWN:
		event.key = Key::Down;
		break;
	case VK_TAB:
		event.key = (GetKeyState(VK_SHIFT) & 0x8000) ? Key::Other : Key::Tab;
		break;
	default: {
		BYTE keyboard[256]{};
		GetKeyboardState(keyboard);
		wchar_t text[8]{};
		int count = ToUnicodeEx(static_cast<UINT>(key),
								(static_cast<UINT>(flags) >> 16) & 0xff,
								keyboard, text, 8, 4, GetKeyboardLayout(0));
		if (count == 1 && text[0] >= 32 && text[0] <= 126) {
			event.key = Key::Text;
			event.text = static_cast<char>(text[0]);
		}
	}
	}
	return event;
}
HRESULT selection_end(ITfContext *context, TfEditCookie cookie,
					  ITfRange *range) {
	ComPtr<ITfRange> caret;
	auto status = range->Clone(caret.put());
	if (FAILED(status))
		return status;
	status = caret->Collapse(cookie, TF_ANCHOR_END);
	if (FAILED(status))
		return status;
	TF_SELECTION selection{};
	selection.range = caret.get();
	selection.style.ase = TF_AE_NONE;
	selection.style.fInterimChar = FALSE;
	return context->SetSelection(cookie, 1, &selection);
}
} // namespace
class TextService final : public ITfTextInputProcessorEx,
						  public ITfKeyEventSink,
						  public ITfThreadMgrEventSink,
						  public ITfCompositionSink,
						  public ITfDisplayAttributeProvider,
						  public ITfTextLayoutSink {
	ModuleLifetime lifetime_;
	std::atomic<ULONG> refs_{1};
	ComPtr<ITfThreadMgr> manager_;
	TfClientId client_ = TF_CLIENTID_NULL;
	DWORD sink_ = TF_INVALID_COOKIE;
	bool keys_advised_ = false;
	std::shared_ptr<CandidateWindow> window_;
	ComPtr<LanguageBar> language_bar_;
	bool language_bar_added_ = false;
	std::shared_ptr<ContextState> current_;
	std::vector<std::weak_ptr<ContextState>> states_;
	KeyTracker keys_;
	InputModeState saved_mode_;
	HRESULT request(const std::shared_ptr<ContextState> &state,
					std::function<HRESULT(TfEditCookie)> action,
					bool synchronous = false, bool read_only = false) {
		ComPtr<TextService> keep(this);
		auto edit = new (std::nothrow) EditSession(
			[keep = std::move(keep), state, generation = state->generation,
			 action = std::move(action)](TfEditCookie cookie) {
				return state->generation == generation ? action(cookie)
													   : S_FALSE;
			});
		if (!edit)
			return E_OUTOFMEMORY;
		HRESULT performed = E_FAIL;
		HRESULT status = state->context->RequestEditSession(
			client_, edit,
			(synchronous ? TF_ES_SYNC : TF_ES_ASYNCDONTCARE) |
				(read_only ? TF_ES_READ : TF_ES_READWRITE),
			&performed);
		edit->Release();
		return FAILED(status) ? status : performed;
	}
	HRESULT render(const std::shared_ptr<ContextState> &state,
				   TfEditCookie cookie, const std::u16string &commit,
				   const std::u16string &marked) {
		ComPtr<ITfRange> range;
		if (state->composition) {
			HRESULT status = state->composition->GetRange(range.put());
			if (FAILED(status))
				return status;
			if (!commit.empty() || marked.empty()) {
				auto text = wide(commit);
				status = range->SetText(cookie, 0, text.c_str(),
										static_cast<LONG>(text.size()));
				if (FAILED(status))
					return status;
				set_input_attribute(state->context.get(), cookie, range.get(),
									true);
				auto composition = std::move(state->composition);
				status = composition->EndComposition(cookie);
				if (FAILED(status))
					return status;
				status =
					selection_end(state->context.get(), cookie, range.get());
				if (FAILED(status))
					return status;
			} else {
				auto text = wide(marked);
				status = range->SetText(cookie, 0, text.c_str(),
										static_cast<LONG>(text.size()));
				if (FAILED(status))
					return status;
				set_input_attribute(state->context.get(), cookie, range.get());
				selection_end(state->context.get(), cookie, range.get());
				update_caret(state, cookie, range.get());
				state->session->acknowledge_cleanup();
				return S_OK;
			}
		} else if (!commit.empty()) {
			ComPtr<ITfInsertAtSelection> insertion;
			HRESULT status = state->context.as(insertion);
			if (FAILED(status))
				return status;
			auto text = wide(commit);
			status = insertion->InsertTextAtSelection(
				cookie, 0, text.c_str(), static_cast<LONG>(text.size()),
				range.put());
			if (FAILED(status))
				return status;
			status = selection_end(state->context.get(), cookie, range.get());
			if (FAILED(status))
				return status;
		}
		if (!marked.empty()) {
			ComPtr<ITfInsertAtSelection> insertion;
			HRESULT status = state->context.as(insertion);
			if (FAILED(status))
				return status;
			auto text = wide(marked);
			status = insertion->InsertTextAtSelection(
				cookie, TF_IAS_NO_DEFAULT_COMPOSITION, text.c_str(),
				static_cast<LONG>(text.size()), range.put());
			if (FAILED(status))
				return status;
			ComPtr<ITfContextComposition> compositions;
			status = state->context.as(compositions);
			if (FAILED(status))
				return status;
			status = compositions->StartComposition(cookie, range.get(), this,
													state->composition.put());
			if (FAILED(status))
				return status;
			set_input_attribute(state->context.get(), cookie, range.get());
			selection_end(state->context.get(), cookie, range.get());
		}
		if (!range) {
			TF_SELECTION selection{};
			ULONG count = 0;
			if (SUCCEEDED(state->context->GetSelection(
					cookie, TF_DEFAULT_SELECTION, 1, &selection, &count)) &&
				count == 1) {
				range = ComPtr<ITfRange>(selection.range);
				selection.range->Release();
			}
		}
		if (range)
			update_caret(state, cookie, range.get());
		state->session->acknowledge_cleanup();
		return S_OK;
	}
	void update_caret(const std::shared_ptr<ContextState> &state,
					  TfEditCookie cookie, ITfRange *range) {
		ComPtr<ITfContextView> context_view;
		HRESULT status = state->context->GetActiveView(context_view.put());
		BOOL clipped = FALSE;
		RECT caret{};
		ComPtr<ITfRange> end;
		if (SUCCEEDED(status))
			status = range->Clone(end.put());
		if (SUCCEEDED(status))
			status = end->Collapse(cookie, TF_ANCHOR_END);
		if (SUCCEEDED(status))
			status =
				context_view->GetTextExt(cookie, end.get(), &caret, &clipped);
		auto sample = CaretVisibility::Sample::Hidden;
		if (status == TF_E_NOLAYOUT) {
			sample = CaretVisibility::Sample::Pending;
		} else if (SUCCEEDED(status) && !clipped && caret.bottom > caret.top) {
			state->caret = caret;
			sample = CaretVisibility::Sample::Visible;
		}
		state->caret_visibility.update(sample, GetTickCount64());
		show(state);
	}
	void show(const std::shared_ptr<ContextState> &state) {
		if (current_ != state || !window_)
			return;
		if (state->caret_visibility.visible(GetTickCount64()))
			window_->update(state->session->view(), state->caret);
		else
			window_->hide();
	}

	void finish(const std::shared_ptr<ContextState> &state) {
		if (!state)
			return;
		saved_mode_ = state->session->mode_state();
		state->unadvise_layout();
		auto result = state->session->deactivate();
		request(state, [this, state, commit = std::move(result.commit)](
						   TfEditCookie cookie) {
			return render(state, cookie, commit, {});
		});
	}
	HRESULT focus(ITfContext *context) {
		if (current_ && current_->context.get() == context)
			return S_OK;
		auto previous = std::move(current_);
		finish(previous);
		keys_.reset();
		if (window_)
			window_->hide();
		if (!enabled(context))
			return S_OK;
		try {
			auto state = std::make_shared<ContextState>();
			state->context = ComPtr<ITfContext>(context);
			auto directory = module_directory(), user = user_directory();
			state->session = std::make_unique<RemoteSession>(directory, user);
			state->session->restore_mode(saved_mode_);
			ComPtr<ITfSource> source;
			if (SUCCEEDED(state->context.as(source)))
				source->AdviseSink(IID_ITfTextLayoutSink,
								   static_cast<ITfTextLayoutSink *>(this),
								   &state->layout_sink);
			current_ = state;
			states_.push_back(state);
			return S_OK;
		} catch (...) {
			return E_FAIL;
		}
	}
	HRESULT refresh_layout(const std::shared_ptr<ContextState> &state) {
		if (state->layout_pending)
			return S_OK;
		state->layout_pending = true;
		auto status = request(
			state,
			[this, state](TfEditCookie cookie) {
				state->layout_pending = false;
				ComPtr<ITfRange> range;
				if (state->composition)
					state->composition->GetRange(range.put());
				if (!range) {
					TF_SELECTION selection{};
					ULONG count = 0;
					if (SUCCEEDED(state->context->GetSelection(
							cookie, TF_DEFAULT_SELECTION, 1, &selection,
							&count)) &&
						count == 1) {
						range = ComPtr<ITfRange>(selection.range);
						selection.range->Release();
					}
				}
				if (range)
					update_caret(state, cookie, range.get());
				return S_OK;
			},
			false, true);
		if (FAILED(status))
			state->layout_pending = false;
		return status;
	}
	void tick() {
		if (!current_ || !window_)
			return;
		try {
			auto state = current_;
			if (state->caret_visibility.retry(GetTickCount64()))
				refresh_layout(state);
			if (!state->caret_visibility.visible(GetTickCount64()))
				window_->hide();
			if (language_bar_)
				language_bar_->set_mode(state->session->view().mode);
			bool changed = state->session->poll();
			if (changed) {
				request(state, [this, state](TfEditCookie cookie) {
					return render(state, cookie, {}, state->session->document_composition());
				});
				show(state);
			}
		} catch (...) { /* Keep the active dictionary and input available on I/O
						   failure. */
		}
	}
	void flush_passthrough(ITfContext *context, const Event &event) {
		if (!current_ || current_->context.get() != context)
			return;
		auto state = current_;
		if (state->session->needs_cleanup()) {
			request(state, [this, state](TfEditCookie cookie) { return render(state, cookie, {}, {}); }, true);
			return;
		}
		if (state->session->view().composition.empty() &&
			state->session->phase() == RemoteSession::Phase::Normal)
			return;
		request(
			state,
			[this, state, event](TfEditCookie cookie) {
				auto result = state->session->handle(event);
				return render(state, cookie, result.commit,
							  state->session->document_composition());
			},
			true);
	}

  public:
	TextService() = default;
	~TextService() = default;
	HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid,
											 void **result) override {
		if (!result)
			return E_POINTER;
		*result = nullptr;
		if (iid == IID_IUnknown || iid == IID_ITfTextInputProcessor ||
			iid == IID_ITfTextInputProcessorEx)
			*result = static_cast<ITfTextInputProcessorEx *>(this);
		else if (iid == IID_ITfKeyEventSink)
			*result = static_cast<ITfKeyEventSink *>(this);
		else if (iid == IID_ITfThreadMgrEventSink)
			*result = static_cast<ITfThreadMgrEventSink *>(this);
		else if (iid == IID_ITfCompositionSink)
			*result = static_cast<ITfCompositionSink *>(this);
		else if (iid == IID_ITfDisplayAttributeProvider)
			*result = static_cast<ITfDisplayAttributeProvider *>(this);
		else if (iid == IID_ITfTextLayoutSink)
			*result = static_cast<ITfTextLayoutSink *>(this);
		if (!*result)
			return E_NOINTERFACE;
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
	HRESULT STDMETHODCALLTYPE Activate(ITfThreadMgr *manager,
									   TfClientId client) override {
		return ActivateEx(manager, client, 0);
	}
	HRESULT STDMETHODCALLTYPE ActivateEx(ITfThreadMgr *manager,
										 TfClientId client,
										 DWORD flags) override {
		try {
			return activate(manager, client, flags);
		} catch (...) {
			try {
				Deactivate();
			} catch (...) {
			}
			return E_FAIL;
		}
	}
	HRESULT activate(ITfThreadMgr *manager, TfClientId client, DWORD flags) {
		if (!manager || manager_)
			return E_INVALIDARG;
		if (flags & TF_TMAE_SECUREMODE)
			return E_ACCESSDENIED;
		manager_ = ComPtr<ITfThreadMgr>(manager);
		client_ = client;
		ComPtr<ITfSource> source;
		HRESULT status = manager_.as(source);
		if (SUCCEEDED(status))
			status = source->AdviseSink(
				IID_ITfThreadMgrEventSink,
				static_cast<ITfThreadMgrEventSink *>(this), &sink_);
		ComPtr<ITfKeystrokeMgr> keystrokes;
		if (SUCCEEDED(status))
			status = manager_.as(keystrokes);
		if (SUCCEEDED(status)) {
			status = keystrokes->AdviseKeyEventSink(client_, this, TRUE);
			keys_advised_ = SUCCEEDED(status);
		}
		if (FAILED(status)) {
			Deactivate();
			return status;
		}
		window_ = std::make_shared<CandidateWindow>();
		if (!window_->create([this] { tick(); })) {
			Deactivate();
			return E_FAIL;
		}
		window_->reload = [this] {
			if (current_)
				current_->session->request_reload();
		};
		window_->open_directory = [] {
			try {
				auto directory = user_directory();
				std::filesystem::create_directories(directory);
				ShellExecuteW(nullptr, L"open", directory.c_str(), nullptr,
							  nullptr, SW_SHOWNORMAL);
			} catch (...) {
			}
		};
		window_->delete_word = [this](std::u16string word, std::string code) {
			if (!current_)
				return;
			try {
				current_->session->delete_phrase(word, code);
				show(current_);
			} catch (...) {
				MessageBeep(MB_ICONWARNING);
			}
		};
		auto bar = new (std::nothrow) LanguageBar;
		if (bar) {
			language_bar_ = ComPtr<LanguageBar>(bar);
			bar->Release();
			language_bar_->reload = window_->reload;
			language_bar_->open_directory = window_->open_directory;
			try {
				auto text =
					read_optional_file(module_directory() / L"package.json");
				if (text.compare(0, 3, "\xef\xbb\xbf") == 0)
					text.erase(0, 3);
				auto manifest = Json::parse(text);
				auto source = manifest.object().find("developmentSourcePath");
				if (source != manifest.object().end()) {
					auto script =
						std::filesystem::u8path(source->second.string()) /
						L"scripts/reload-windows.ps1";
					if (std::filesystem::is_regular_file(script))
						language_bar_->rebuild = [script] {
							std::wstring parameters =
								L"-NoProfile -ExecutionPolicy Bypass -File \"" +
								script.wstring() + L"\" -Architecture ";
#if defined(_M_ARM64) || defined(__aarch64__)
							parameters += L"ARM64";
#else
							parameters += L"x64";
#endif
							wchar_t system[MAX_PATH]{};
							if (!GetSystemDirectoryW(system, MAX_PATH))
								throw std::runtime_error("无法定位 PowerShell");
							auto powershell =
								std::filesystem::path(system) /
								L"WindowsPowerShell/v1.0/powershell.exe";
							if (reinterpret_cast<INT_PTR>(ShellExecuteW(
									nullptr, L"open", powershell.c_str(),
									parameters.c_str(), nullptr,
									SW_SHOWNORMAL)) <= 32)
								throw std::runtime_error("无法启动更新脚本");
						};
				}
			} catch (...) { /* Relocatable distribution packages need no
							   source-update command. */
			}

			ComPtr<ITfLangBarItemMgr> items;
			if (SUCCEEDED(manager_.as(items)))
				language_bar_added_ =
					SUCCEEDED(items->AddItem(language_bar_.get()));
		}
		ComPtr<ITfDocumentMgr> document;
		if (SUCCEEDED(manager_->GetFocus(document.put())) && document)
			OnSetFocus(document.get(), nullptr);
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE Deactivate() override {
		auto previous = std::move(current_);
		finish(previous);
		keys_.reset();
		if (language_bar_) {
			language_bar_->disconnect();
			if (manager_ && language_bar_added_) {
				ComPtr<ITfLangBarItemMgr> items;
				if (SUCCEEDED(manager_.as(items)))
					items->RemoveItem(language_bar_.get());
			}
			language_bar_added_ = false;
			language_bar_.reset();
		}
		if (window_)
			window_->disconnect();
		window_.reset();
		if (manager_) {
			if (keys_advised_) {
				ComPtr<ITfKeystrokeMgr> keys;
				if (SUCCEEDED(manager_.as(keys)))
					keys->UnadviseKeyEventSink(client_);
			}
			if (sink_ != TF_INVALID_COOKIE) {
				ComPtr<ITfSource> source;
				if (SUCCEEDED(manager_.as(source)))
					source->UnadviseSink(sink_);
			}
		}
		keys_advised_ = false;
		sink_ = TF_INVALID_COOKIE;
		manager_.reset();
		client_ = TF_CLIENTID_NULL;
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE OnSetFocus(BOOL foreground) override {
		if (!foreground) {
			auto previous = std::move(current_);
			finish(previous);
			keys_.reset();
			if (window_)
				window_->hide();
		}
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE OnTestKeyDown(ITfContext *context, WPARAM key,
											LPARAM flags,
											BOOL *eaten) override {
		if (!eaten)
			return E_POINTER;
		*eaten = FALSE;
		if (!enabled(context))
			return S_OK;
		if (modifier(key, flags)) {
			*eaten = TRUE;
			return S_OK;
		}
		if (FAILED(focus(context)) || !current_)
			return S_OK;
		auto event = keys_.key_down(translate(key, flags));
		*eaten = current_->session->wants_event(event);
		if (!*eaten)
			flush_passthrough(context, event);
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE OnKeyDown(ITfContext *context, WPARAM key,
										LPARAM flags, BOOL *eaten) override {
		if (!eaten)
			return E_POINTER;
		*eaten = FALSE;
		if (auto mod = modifier(key, flags)) {
			keys_.modifier_down(*mod, (flags & (1LL << 30)) != 0);
			return S_OK;
		}
		if (!current_ || current_->context.get() != context ||
			!enabled(context))
			return S_OK;
		auto state = current_;
		auto event = keys_.key_down(translate(key, flags));
		if (!state->session->wants_event(event)) {
			flush_passthrough(context, event);
			return S_OK;
		}
		*eaten = TRUE;
		auto result = state->session->handle(event);
		if (!result.handled) {
			if (event.key == Key::Text)
				result.commit += static_cast<char16_t>(event.text);
			if (event.key == Key::Tab)
				result.commit += u'\t';
		}
		if (result.beep)
			MessageBeep(MB_OK);
		auto marked = state->session->document_composition();
		HRESULT status =
			request(state, [this, state, commit = std::move(result.commit),
							marked = std::move(marked)](TfEditCookie cookie) {
				return render(state, cookie, commit, marked);
			});
		if (FAILED(status)) {
			*eaten = FALSE;
			return status;
		}
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE OnTestKeyUp(ITfContext *, WPARAM key,
										  LPARAM flags, BOOL *eaten) override {
		if (!eaten)
			return E_POINTER;
		*eaten = modifier(key, flags).has_value();
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE OnKeyUp(ITfContext *context, WPARAM key,
									  LPARAM flags, BOOL *eaten) override {
		if (!eaten)
			return E_POINTER;
		*eaten = FALSE;
		auto mod = modifier(key, flags);
		if (!mod)
			return S_OK;
		auto event = keys_.modifier_up(*mod);
		if (translate(key, flags).shortcut)
			event.reset();
		if (*mod == KeyTracker::Modifier::LeftShift &&
			(GetKeyState(VK_RSHIFT) & 0x8000))
			event.reset();
		if (*mod == KeyTracker::Modifier::RightShift &&
			(GetKeyState(VK_LSHIFT) & 0x8000))
			event.reset();
		if (!event || !enabled(context) || FAILED(focus(context)) || !current_)
			return S_OK;
		auto state = current_;
		*eaten = TRUE;
		auto result = state->session->handle(*event);
		auto marked = state->session->document_composition();
		return request(state,
					   [this, state, commit = std::move(result.commit),
						marked = std::move(marked)](TfEditCookie cookie) {
						   return render(state, cookie, commit, marked);
					   });
	}
	HRESULT STDMETHODCALLTYPE OnPreservedKey(ITfContext *, REFGUID,
											 BOOL *eaten) override {
		if (!eaten)
			return E_POINTER;
		*eaten = FALSE;
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE OnInitDocumentMgr(ITfDocumentMgr *) override {
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE
	OnUninitDocumentMgr(ITfDocumentMgr *document) override {
		if (current_) {
			ComPtr<ITfDocumentMgr> owner;
			if (SUCCEEDED(current_->context->GetDocumentMgr(owner.put())) &&
				owner.get() == document) {
				auto previous = std::move(current_);
				finish(previous);
				if (window_)
					window_->hide();
			}
		}
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE OnSetFocus(ITfDocumentMgr *document,
										 ITfDocumentMgr *) override {
		ComPtr<ITfContext> context;
		if (document)
			document->GetTop(context.put());
		return focus(context.get());
	}
	HRESULT STDMETHODCALLTYPE OnPushContext(ITfContext *context) override {
		return focus(context);
	}
	HRESULT STDMETHODCALLTYPE OnPopContext(ITfContext *context) override {
		if (current_ && current_->context.get() == context) {
			auto previous = std::move(current_);
			finish(previous);
			if (window_)
				window_->hide();
		}
		return S_OK;
	}
	HRESULT STDMETHODCALLTYPE OnLayoutChange(ITfContext *context,
											 TfLayoutCode code,
											 ITfContextView *) override {
		if (!current_ || current_->context.get() != context)
			return S_OK;
		auto state = current_;
		if (code == TF_LC_DESTROY) {
			state->caret_visibility.reset();
			if (window_)
				window_->hide();
			return S_OK;
		}
		return refresh_layout(state);
	}
	HRESULT STDMETHODCALLTYPE
	EnumDisplayAttributeInfo(IEnumTfDisplayAttributeInfo **result) override {
		return create_attribute_enumerator(result);
	}
	HRESULT STDMETHODCALLTYPE GetDisplayAttributeInfo(
		REFGUID guid, ITfDisplayAttributeInfo **result) override {
		if (!result)
			return E_POINTER;
		*result = nullptr;
		return guid == input_attribute_id ? create_attribute_info(result)
										  : E_INVALIDARG;
	}
	HRESULT STDMETHODCALLTYPE OnCompositionTerminated(
		TfEditCookie, ITfComposition *composition) override {
		for (auto it = states_.begin(); it != states_.end();) {
			if (auto state = it->lock()) {
				if (state->composition.get() == composition) {
					++state->generation;
					state->layout_pending = false;
					state->composition.reset();
					state->session->discard();
					(void)state->session->deactivate();
					if (current_ == state && window_)
						window_->hide();
				}
				++it;
			} else
				it = states_.erase(it);
		}
		return S_OK;
	}
};
HRESULT create_text_service(REFIID iid, void **result) {
	if (!result)
		return E_POINTER;
	*result = nullptr;
	auto service = new (std::nothrow) TextService;
	if (!service)
		return E_OUTOFMEMORY;
	auto status = service->QueryInterface(iid, result);
	service->Release();
	return status;
}
} // namespace taosu::win
