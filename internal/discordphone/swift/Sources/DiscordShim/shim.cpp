// discordphone's shim over Discord's Social SDK on iOS, in builds that have
// the SDK alone (#1151): the C API of include/discordshim.h, which the
// module's Swift calls, over the SDK's C API, cdiscord.h. It is C++ only
// to import the SDK's framework, whose module holds its C++ header too;
// it calls the C API alone, as Android's shim (kotlin/src/main/c) does.
// The Swift makes every call on one queue, which runs the SDK's callbacks
// too.

#include <discord_partner_sdk/cdiscord.h>

#include <atomic>
#include <cstdlib>
#include <cstring>
#include <new>
#include <string>

#include "discordshim.h"

struct dshim_client {
	Discord_Client client;
	uint64_t app;
	dshim_log log;
	// The error of the connection's last change, and its detail, which
	// the SDK's status callback writes.
	std::atomic<int> error{0};
	std::atomic<int> detail{0};
};

// dshim_answer is the answer to a call of the SDK's, which its callback
// writes and the Swift reads: both hold it, and the last to let go frees
// it. The SDK lets go by the free function it is given, once it won't call
// the callback, whether it did or not.
struct dshim_answer {
	std::atomic<int> refs{2};
	std::atomic<int> state{DSHIM_PENDING};
	int error = 0;
	int http = 0;
	std::string text[3];
	int64_t number[2] = {0, 0};
};

namespace {

void answer_free(void *p) { dshim_answer_release(static_cast<dshim_answer *>(p)); }

void nothing_free(void *) {}

// string is s as the SDK takes it, which copies what it is given.
Discord_String string(const char *s) { return Discord_String{(uint8_t *)s, s ? std::strlen(s) : 0}; }

// take is the text the SDK gave, which it leaves the callee to free.
std::string take(Discord_String s) {
	std::string t(reinterpret_cast<const char *>(s.ptr), s.ptr ? s.size : 0);
	Discord_Free(s.ptr);
	return t;
}

// settle sets the answer a of result, which it owns: done, or failed with
// the SDK's words of the failure. Done, done fills in what it carries
// first. It returns whether it succeeded.
bool settle(dshim_answer *a, Discord_ClientResult *result) {
	bool ok = Discord_ClientResult_Successful(result);
	if (!ok) {
		Discord_String s{};
		Discord_ClientResult_Error(result, &s);
		a->text[0] = take(s);
		if (a->text[0].empty()) {
			Discord_ClientResult_ToString(result, &s);
			a->text[0] = take(s);
		}
		a->error = Discord_ClientResult_Type(result);
		a->http = Discord_ClientResult_Status(result);
	}
	Discord_ClientResult_Drop(result);
	return ok;
}

dshim_answer *answer() { return new (std::nothrow) dshim_answer; }

void finish(dshim_answer *a, bool ok) { a->state.store(ok ? DSHIM_DONE : DSHIM_FAILED); }

void plain(Discord_ClientResult *result, void *data) {
	auto a = static_cast<dshim_answer *>(data);
	finish(a, settle(a, result));
}

void authorized(Discord_ClientResult *result, Discord_String code, Discord_String redirect, void *data) {
	auto a = static_cast<dshim_answer *>(data);
	std::string c = take(code), r = take(redirect);
	bool ok = settle(a, result);
	if (ok) {
		a->text[0] = c;
		a->text[1] = r;
	}
	finish(a, ok);
}

void tokens(Discord_ClientResult *result, Discord_String access, Discord_String refresh,
            Discord_AuthorizationTokenType, int32_t expires, Discord_String scopes, void *data) {
	auto a = static_cast<dshim_answer *>(data);
	std::string t = take(access), r = take(refresh), s = take(scopes);
	bool ok = settle(a, result);
	if (ok) {
		a->text[0] = t;
		a->text[1] = r;
		a->text[2] = s;
		a->number[0] = expires;
	}
	finish(a, ok);
}

void user(Discord_ClientResult *result, uint64_t id, Discord_String name, void *data) {
	auto a = static_cast<dshim_answer *>(data);
	std::string n = take(name);
	bool ok = settle(a, result);
	if (ok) {
		a->text[0] = n;
		a->number[0] = (int64_t)id;
	}
	finish(a, ok);
}

void status_changed(Discord_Client_Status, Discord_Client_Error error, int32_t detail, void *data) {
	auto c = static_cast<dshim_client *>(data);
	c->error.store(error);
	c->detail.store(detail);
}

void logged(Discord_String message, Discord_LoggingSeverity severity, void *data) {
	auto c = static_cast<dshim_client *>(data);
	if (c->log != nullptr && message.ptr != nullptr) {
		c->log(reinterpret_cast<const char *>(message.ptr), message.size, severity);
	}
	Discord_Free(message.ptr);
}

// set calls setter on o with s, unless s is unset or empty.
template <typename T> void set(T *o, void (*setter)(T *, Discord_String *), const char *s) {
	if (s != nullptr && *s != '\0') {
		Discord_String v = string(s);
		setter(o, &v);
	}
}

} // namespace

extern "C" {

dshim_client *dshim_client_new(uint64_t app, dshim_log log, int severity) {
	auto c = new (std::nothrow) dshim_client;
	if (c == nullptr) {
		return nullptr;
	}
	c->app = app;
	c->log = log;
	Discord_Client_Init(&c->client);
	Discord_Client_SetApplicationId(&c->client, app);
	Discord_Client_SetStatusChangedCallback(&c->client, status_changed, nothing_free, c);
	if (log != nullptr) {
		Discord_Client_AddLogCallback(&c->client, logged, nothing_free, c, (Discord_LoggingSeverity)severity);
	}
	return c;
}

void dshim_client_drop(dshim_client *c) {
	Discord_Client_Drop(&c->client);
	delete c;
}

void dshim_run_callbacks(void) { Discord_RunCallbacks(); }

int dshim_status(dshim_client *c) { return Discord_Client_GetStatus(&c->client); }

int dshim_status_error(dshim_client *c) { return c->error.load(); }

int dshim_status_detail(dshim_client *c) { return c->detail.load(); }

void dshim_connect(dshim_client *c) {
	c->error.store(0);
	c->detail.store(0);
	Discord_Client_Connect(&c->client);
}

void dshim_disconnect(dshim_client *c) { Discord_Client_Disconnect(&c->client); }

dshim_answer *dshim_authorize(dshim_client *c) {
	dshim_answer *a = answer();
	if (a == nullptr) {
		return nullptr;
	}
	Discord_AuthorizationCodeVerifier verifier{};
	Discord_Client_CreateAuthorizationCodeVerifier(&c->client, &verifier);
	Discord_String v{};
	Discord_AuthorizationCodeVerifier_Verifier(&verifier, &v);
	a->text[2] = take(v);
	Discord_AuthorizationCodeChallenge challenge{};
	Discord_AuthorizationCodeVerifier_Challenge(&verifier, &challenge);

	Discord_AuthorizationArgs args{};
	Discord_AuthorizationArgs_Init(&args);
	Discord_AuthorizationArgs_SetClientId(&args, c->app);
	Discord_String scopes{};
	Discord_Client_GetDefaultPresenceScopes(&scopes);
	Discord_AuthorizationArgs_SetScopes(&args, scopes);
	Discord_Free(scopes.ptr);
	Discord_AuthorizationArgs_SetCodeChallenge(&args, &challenge);
	Discord_Client_Authorize(&c->client, &args, authorized, answer_free, a);
	Discord_AuthorizationArgs_Drop(&args);
	Discord_AuthorizationCodeChallenge_Drop(&challenge);
	Discord_AuthorizationCodeVerifier_Drop(&verifier);
	return a;
}

void dshim_abort_authorize(dshim_client *c) { Discord_Client_AbortAuthorize(&c->client); }

dshim_answer *dshim_get_token(dshim_client *c, const char *code, const char *verifier, const char *redirect) {
	dshim_answer *a = answer();
	if (a != nullptr) {
		Discord_Client_GetToken(&c->client, c->app, string(code), string(verifier), string(redirect), tokens,
		                        answer_free, a);
	}
	return a;
}

dshim_answer *dshim_refresh_token(dshim_client *c, const char *refresh) {
	dshim_answer *a = answer();
	if (a != nullptr) {
		Discord_Client_RefreshToken(&c->client, c->app, string(refresh), tokens, answer_free, a);
	}
	return a;
}

dshim_answer *dshim_revoke_token(dshim_client *c, const char *token) {
	dshim_answer *a = answer();
	if (a != nullptr) {
		Discord_Client_RevokeToken(&c->client, c->app, string(token), plain, answer_free, a);
	}
	return a;
}

dshim_answer *dshim_fetch_user(dshim_client *c, const char *access) {
	dshim_answer *a = answer();
	if (a != nullptr) {
		Discord_Client_FetchCurrentUser(&c->client, Discord_AuthorizationTokenType_Bearer, string(access), user,
		                                answer_free, a);
	}
	return a;
}

dshim_answer *dshim_update_token(dshim_client *c, const char *access) {
	dshim_answer *a = answer();
	if (a != nullptr) {
		Discord_Client_UpdateToken(&c->client, Discord_AuthorizationTokenType_Bearer, string(access), plain,
		                           answer_free, a);
	}
	return a;
}

dshim_answer *dshim_update(dshim_client *c, int type, const char *name, int display, const char *details,
                           const char *state, int64_t start, int64_t end, const char *large_image,
                           const char *large_text, const char *small_image, const char *small_text,
                           const char *label1, const char *url1, const char *label2, const char *url2) {
	dshim_answer *a = answer();
	if (a == nullptr) {
		return nullptr;
	}
	Discord_Activity act;
	Discord_Activity_Init(&act);
	Discord_Activity_SetType(&act, (Discord_ActivityTypes)type);
	Discord_Activity_SetName(&act, string(name));
	Discord_StatusDisplayTypes shown = (Discord_StatusDisplayTypes)display;
	Discord_Activity_SetStatusDisplayType(&act, &shown);
	set(&act, Discord_Activity_SetDetails, details);
	set(&act, Discord_Activity_SetState, state);
	if (start != 0 || end != 0) {
		Discord_ActivityTimestamps t;
		Discord_ActivityTimestamps_Init(&t);
		if (start != 0) {
			Discord_ActivityTimestamps_SetStart(&t, (uint64_t)start);
		}
		if (end != 0) {
			Discord_ActivityTimestamps_SetEnd(&t, (uint64_t)end);
		}
		Discord_Activity_SetTimestamps(&act, &t);
		Discord_ActivityTimestamps_Drop(&t);
	}
	const char *texts[] = {large_image, large_text, small_image, small_text};
	bool assets = false;
	for (const char *s : texts) {
		assets = assets || (s != nullptr && *s != '\0');
	}
	if (assets) {
		Discord_ActivityAssets as;
		Discord_ActivityAssets_Init(&as);
		set(&as, Discord_ActivityAssets_SetLargeImage, large_image);
		set(&as, Discord_ActivityAssets_SetLargeText, large_text);
		set(&as, Discord_ActivityAssets_SetSmallImage, small_image);
		set(&as, Discord_ActivityAssets_SetSmallText, small_text);
		Discord_Activity_SetAssets(&act, &as);
		Discord_ActivityAssets_Drop(&as);
	}
	const char *buttons[][2] = {{label1, url1}, {label2, url2}};
	for (auto &b : buttons) {
		if (b[0] == nullptr || *b[0] == '\0' || b[1] == nullptr || *b[1] == '\0') {
			continue;
		}
		Discord_ActivityButton button;
		Discord_ActivityButton_Init(&button);
		Discord_ActivityButton_SetLabel(&button, string(b[0]));
		Discord_ActivityButton_SetUrl(&button, string(b[1]));
		Discord_Activity_AddButton(&act, &button);
		Discord_ActivityButton_Drop(&button);
	}
	Discord_Client_UpdateRichPresence(&c->client, &act, plain, answer_free, a);
	Discord_Activity_Drop(&act);
	return a;
}

void dshim_clear(dshim_client *c) { Discord_Client_ClearRichPresence(&c->client); }

int dshim_answer_state(const dshim_answer *a) { return a->state.load(); }

const char *dshim_answer_text(const dshim_answer *a, int i) {
	if (i < 0 || i >= 3 || a->state.load() == DSHIM_PENDING) {
		return "";
	}
	return a->text[i].c_str();
}

int64_t dshim_answer_number(const dshim_answer *a, int i) {
	if (i < 0 || i >= 2 || a->state.load() != DSHIM_DONE) {
		return 0;
	}
	return a->number[i];
}

int dshim_answer_error(const dshim_answer *a) { return a->state.load() == DSHIM_FAILED ? a->error : 0; }

int dshim_answer_http(const dshim_answer *a) { return a->state.load() == DSHIM_FAILED ? a->http : 0; }

void dshim_answer_release(dshim_answer *a) {
	if (a->refs.fetch_sub(1) == 1) {
		delete a;
	}
}

// The notices the SDK comes with, which Package.swift has the compiler find
// beside its lib folder, NUL-terminated.
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wc23-extensions"
static const char notices[] = {
#embed <License-Notices.txt>
	, 0};
#pragma clang diagnostic pop

const char *dshim_notices(void) { return notices; }
}
