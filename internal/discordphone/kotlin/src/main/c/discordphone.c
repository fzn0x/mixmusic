// discordphone's C, in builds that have Discord's Social SDK alone
// (#1151): the JNI of SdkNative, in Discordphone.kt, over the SDK's C API,
// cdiscord.h, the API its C++ header wraps. The Kotlin makes every call on
// one thread, which runs the SDK's callbacks too. Strings come as UTF-8
// byte arrays, which the SDK takes as they are, where JNI's own strings
// are a modified UTF-8.

#include <jni.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#include "cdiscord.h"

#define JNI(name) Java_com_github_fzn0x_mixmusic_internal_discordphone_SdkNative_##name

// The states of an update, as Discordphone.kt reads them.
enum {
	UPDATE_PENDING = 0,    // the SDK hasn't answered yet
	UPDATE_DONE = 1,       // the status shows
	UPDATE_NO_DISCORD = 2, // the Discord app didn't take it: missing, signed out, or not answering
	UPDATE_FAILED = 3,     // the SDK refused it otherwise
};

// update is the answer to an UpdateRichPresence, which its callback writes
// and the Kotlin reads: both hold it, and the last to let go frees it. The
// SDK lets go by the free function it is given, once it won't call the
// callback, whether it did or not.
typedef struct {
	atomic_int refs;
	atomic_int state;
	// message is the SDK's words of a failure, written before state.
	jbyte *message;
	jsize length;
} update;

static void update_release(void *p) {
	update *u = p;
	if (atomic_fetch_sub(&u->refs, 1) == 1) {
		free(u->message);
		free(u);
	}
}

// updated is UpdateRichPresence's callback, which owns result.
static void updated(Discord_ClientResult *result, void *data) {
	update *u = data;
	int state = UPDATE_DONE;
	if (!Discord_ClientResult_Successful(result)) {
		Discord_String s = {0};
		Discord_ClientResult_ToString(result, &s);
		if (s.ptr != NULL && (u->message = malloc(s.size + 1)) != NULL) {
			memcpy(u->message, s.ptr, s.size);
			u->length = (jsize)s.size;
		}
		Discord_Free(s.ptr);
		switch (Discord_ClientResult_Type(result)) {
		case Discord_ErrorType_NetworkError:
		case Discord_ErrorType_ClientNotReady:
		case Discord_ErrorType_RPCError:
			state = UPDATE_NO_DISCORD;
			break;
		default:
			state = UPDATE_FAILED;
		}
	}
	atomic_store(&u->state, state);
	Discord_ClientResult_Drop(result);
}

// text copies the UTF-8 of a, unless it is null, into s, which the caller
// frees: the SDK copies what it is given.
static int text(JNIEnv *env, jbyteArray a, Discord_String *s) {
	if (a == NULL) {
		return 0;
	}
	jsize n = (*env)->GetArrayLength(env, a);
	s->ptr = malloc(n > 0 ? (size_t)n : 1);
	if (s->ptr == NULL) {
		return 0;
	}
	s->size = (size_t)n;
	(*env)->GetByteArrayRegion(env, a, 0, n, (jbyte *)s->ptr);
	return 1;
}

static Discord_Client *client_of(jlong c) { return (Discord_Client *)(intptr_t)c; }

JNIEXPORT jlong JNICALL JNI(create)(JNIEnv *env, jclass cls) {
	Discord_Client *c = malloc(sizeof *c);
	if (c == NULL) {
		return 0;
	}
	Discord_Client_Init(c);
	return (jlong)(intptr_t)c;
}

JNIEXPORT void JNICALL JNI(drop)(JNIEnv *env, jclass cls, jlong c) {
	Discord_Client_Drop(client_of(c));
	free(client_of(c));
}

JNIEXPORT void JNICALL JNI(setApplicationId)(JNIEnv *env, jclass cls, jlong c, jlong id) {
	Discord_Client_SetApplicationId(client_of(c), (uint64_t)id);
}

JNIEXPORT void JNICALL JNI(clear)(JNIEnv *env, jclass cls, jlong c) {
	Discord_Client_ClearRichPresence(client_of(c));
}

JNIEXPORT void JNICALL JNI(runCallbacks)(JNIEnv *env, jclass cls) { Discord_RunCallbacks(); }

// update shows the activity of its arguments, as Discordphone.kt's Activity
// has them, a null array for a text left unset and 0 for a time, and
// returns its update, which release lets go of; 0 when out of memory.
JNIEXPORT jlong JNICALL JNI(update)(JNIEnv *env, jclass cls, jlong c, jint type, jbyteArray name,
                                    jint display, jbyteArray details, jbyteArray state, jlong start,
                                    jlong end, jbyteArray largeImage, jbyteArray largeText,
                                    jbyteArray smallImage, jbyteArray smallText, jobjectArray labels,
                                    jobjectArray urls) {
	update *u = calloc(1, sizeof *u);
	if (u == NULL) {
		return 0;
	}
	atomic_init(&u->refs, 2);
	atomic_init(&u->state, UPDATE_PENDING);

	Discord_Activity a;
	Discord_Activity_Init(&a);
	Discord_Activity_SetType(&a, (Discord_ActivityTypes)type);
	Discord_String s;
	if (text(env, name, &s)) {
		Discord_Activity_SetName(&a, s);
		free(s.ptr);
	}
	Discord_StatusDisplayTypes shown = (Discord_StatusDisplayTypes)display;
	Discord_Activity_SetStatusDisplayType(&a, &shown);
	if (text(env, details, &s)) {
		Discord_Activity_SetDetails(&a, &s);
		free(s.ptr);
	}
	if (text(env, state, &s)) {
		Discord_Activity_SetState(&a, &s);
		free(s.ptr);
	}
	if (start != 0 || end != 0) {
		Discord_ActivityTimestamps t;
		Discord_ActivityTimestamps_Init(&t);
		if (start != 0) {
			Discord_ActivityTimestamps_SetStart(&t, (uint64_t)start);
		}
		if (end != 0) {
			Discord_ActivityTimestamps_SetEnd(&t, (uint64_t)end);
		}
		Discord_Activity_SetTimestamps(&a, &t);
		Discord_ActivityTimestamps_Drop(&t);
	}
	if (largeImage != NULL || largeText != NULL || smallImage != NULL || smallText != NULL) {
		Discord_ActivityAssets as;
		Discord_ActivityAssets_Init(&as);
		if (text(env, largeImage, &s)) {
			Discord_ActivityAssets_SetLargeImage(&as, &s);
			free(s.ptr);
		}
		if (text(env, largeText, &s)) {
			Discord_ActivityAssets_SetLargeText(&as, &s);
			free(s.ptr);
		}
		if (text(env, smallImage, &s)) {
			Discord_ActivityAssets_SetSmallImage(&as, &s);
			free(s.ptr);
		}
		if (text(env, smallText, &s)) {
			Discord_ActivityAssets_SetSmallText(&as, &s);
			free(s.ptr);
		}
		Discord_Activity_SetAssets(&a, &as);
		Discord_ActivityAssets_Drop(&as);
	}
	jsize n = labels == NULL || urls == NULL ? 0 : (*env)->GetArrayLength(env, labels);
	for (jsize i = 0; i < n; i++) {
		jbyteArray label = (*env)->GetObjectArrayElement(env, labels, i);
		jbyteArray url = (*env)->GetObjectArrayElement(env, urls, i);
		Discord_String l, v;
		if (text(env, label, &l)) {
			if (text(env, url, &v)) {
				Discord_ActivityButton b;
				Discord_ActivityButton_Init(&b);
				Discord_ActivityButton_SetLabel(&b, l);
				Discord_ActivityButton_SetUrl(&b, v);
				Discord_Activity_AddButton(&a, &b);
				Discord_ActivityButton_Drop(&b);
				free(v.ptr);
			}
			free(l.ptr);
		}
		(*env)->DeleteLocalRef(env, label);
		(*env)->DeleteLocalRef(env, url);
	}

	Discord_Client_UpdateRichPresence(client_of(c), &a, updated, update_release, u);
	Discord_Activity_Drop(&a);
	return (jlong)(intptr_t)u;
}

JNIEXPORT jint JNICALL JNI(state)(JNIEnv *env, jclass cls, jlong p) {
	return atomic_load(&((update *)(intptr_t)p)->state);
}

// message is the SDK's words of an update that failed, or null.
JNIEXPORT jbyteArray JNICALL JNI(message)(JNIEnv *env, jclass cls, jlong p) {
	update *u = (update *)(intptr_t)p;
	if (atomic_load(&u->state) == UPDATE_PENDING || u->message == NULL) {
		return NULL;
	}
	jbyteArray a = (*env)->NewByteArray(env, u->length);
	if (a != NULL) {
		(*env)->SetByteArrayRegion(env, a, 0, u->length, u->message);
	}
	return a;
}

JNIEXPORT void JNICALL JNI(release)(JNIEnv *env, jclass cls, jlong p) {
	update_release((update *)(intptr_t)p);
}
