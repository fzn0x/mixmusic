// The C API of discordphone's shim over Discord's Social SDK (#1151),
// which the module's Swift calls, in builds that have the SDK alone
// (Package.swift): shim.cpp, over the SDK's own C API, cdiscord.h, which
// Swift can't import, as the SDK's framework also holds its C++ header.
// Every call is made on the module's one queue, which runs the SDK's
// callbacks too (dshim_run_callbacks). Texts are UTF-8, NUL-terminated,
// and NULL for one left unset.

#ifndef DISCORDSHIM_H
#define DISCORDSHIM_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// A client of the SDK, the SDK's Discord_Client, and the status of its
// connection to Discord's gateway.
typedef struct dshim_client dshim_client;

// An answer the SDK gives later, through a callback that
// dshim_run_callbacks runs. The caller and the SDK both hold it: the
// caller lets go with dshim_answer_release.
typedef struct dshim_answer dshim_answer;

// The states of an answer.
enum {
	DSHIM_PENDING = 0, // the SDK hasn't answered yet
	DSHIM_DONE = 1,    // it succeeded
	DSHIM_FAILED = 2,  // it failed: dshim_answer_error and the rest say how
};

// The statuses of a client's connection, as the SDK's
// Discord_Client_Status has them.
enum {
	DSHIM_DISCONNECTED = 0,
	DSHIM_CONNECTING = 1,
	DSHIM_CONNECTED = 2,
	DSHIM_READY = 3,
	DSHIM_RECONNECTING = 4,
	DSHIM_DISCONNECTING = 5,
	DSHIM_HTTP_WAIT = 6,
};

// The errors an answer fails with, as the SDK's Discord_ErrorType has
// them, of those the module tells apart.
enum {
	DSHIM_NETWORK_ERROR = 1,
	DSHIM_HTTP_ERROR = 2,
	DSHIM_CLIENT_NOT_READY = 3,
	DSHIM_ABORTED = 7,
	DSHIM_AUTHORIZATION_FAILED = 8,
};

// dshim_log is told what the SDK logs at or above the severity given to
// dshim_client_new: a line of n bytes, and its severity, as the SDK's
// Discord_LoggingSeverity has them (2 info, 3 warning, 4 error).
typedef void (*dshim_log)(const char *line, size_t n, int severity);

// dshim_client_new makes a client of the application app, whose lines
// at or above severity go to log; NULL when out of memory.
dshim_client *dshim_client_new(uint64_t app, dshim_log log, int severity);
// dshim_client_drop ends the client, its connection and what it awaits.
void dshim_client_drop(dshim_client *c);
// dshim_run_callbacks runs the SDK's callbacks, of every client.
void dshim_run_callbacks(void);

// dshim_status is the status of the client's connection, and
// dshim_status_error and dshim_status_detail the error of the last
// change of it, the SDK's Discord_Client_Error and its detail, as the
// gateway's close code: 0 for none.
int dshim_status(dshim_client *c);
int dshim_status_error(dshim_client *c);
int dshim_status_detail(dshim_client *c);
// dshim_connect connects the client to Discord's gateway, with the token
// dshim_update_token gave it, and dshim_disconnect ends that.
void dshim_connect(dshim_client *c);
void dshim_disconnect(dshim_client *c);

// dshim_authorize has the user approve the application on Discord's page,
// with the scopes of the SDK's presence and a PKCE challenge: in the
// Discord app, or in a sheet of Discord's site. Done, its texts are the
// code (0), the address it came back to (1) and the challenge's verifier
// (2), which dshim_get_token takes.
dshim_answer *dshim_authorize(dshim_client *c);
// dshim_abort_authorize stops the authorization the client awaits.
void dshim_abort_authorize(dshim_client *c);
// dshim_get_token exchanges dshim_authorize's code for tokens, as a public
// client may, and dshim_refresh_token refreshes them: done, their texts
// are the access token (0), the refresh token (1) and the scopes (2), and
// their number 0 how many seconds the access token lasts.
dshim_answer *dshim_get_token(dshim_client *c, const char *code, const char *verifier, const char *redirect);
dshim_answer *dshim_refresh_token(dshim_client *c, const char *refresh);
// dshim_revoke_token has Discord revoke token, and every token of the
// application and the account it's of.
dshim_answer *dshim_revoke_token(dshim_client *c, const char *token);
// dshim_fetch_user asks Discord whose account the access token is of:
// done, its text 0 is the account's name, and its number 0 its ID.
dshim_answer *dshim_fetch_user(dshim_client *c, const char *access);
// dshim_update_token gives the client the access token it connects with.
dshim_answer *dshim_update_token(dshim_client *c, const char *access);

// dshim_update shows an activity of its arguments, as discordphone's
// Activity has them, a time of 0 left unset, and up to two buttons, each
// a label and its address: the status of the account the client is
// connected as.
dshim_answer *dshim_update(dshim_client *c, int type, const char *name, int display, const char *details,
                           const char *state, int64_t start, int64_t end, const char *large_image,
                           const char *large_text, const char *small_image, const char *small_text,
                           const char *label1, const char *url1, const char *label2, const char *url2);
// dshim_clear removes the status.
void dshim_clear(dshim_client *c);

// dshim_answer_state is the answer's state, DSHIM_PENDING until the SDK
// answered.
int dshim_answer_state(const dshim_answer *a);
// dshim_answer_text is text i of an answer that's done, or, of one that
// failed, the SDK's words of the failure (0): "" for none. It lasts as long
// as the answer.
const char *dshim_answer_text(const dshim_answer *a, int i);
// dshim_answer_number is number i of an answer that's done.
int64_t dshim_answer_number(const dshim_answer *a, int i);
// dshim_answer_error is the error an answer failed with, a DSHIM_ error or
// another of the SDK's Discord_ErrorType, and dshim_answer_http its HTTP
// status, 0 for none.
int dshim_answer_error(const dshim_answer *a);
int dshim_answer_http(const dshim_answer *a);
// dshim_answer_release lets go of an answer.
void dshim_answer_release(dshim_answer *a);

// dshim_notices are the notices of the licenses of the SDK and of what it
// includes, which the SDK comes with, License-Notices.txt.
const char *dshim_notices(void);

#ifdef __cplusplus
}
#endif

#endif
