// Byte arrays preserve standard UTF-8, including supplementary characters.
// Never hold a pinned Java array or a Go pointer across a network call.
#include <jni.h>
#include <stdlib.h>
#include "_cgo_export.h"

JNIEXPORT jbyteArray JNICALL
Java_io_github_travismills82_resetwatch_NativeMonitor_run(JNIEnv *env, jobject self,
                                                          jlong id, jbyteArray request) {
    jsize size = (*env)->GetArrayLength(env, request);
    if (size <= 0 || size > 65536) return NULL;
    jbyte *input = malloc((size_t)size);
    if (!input) return NULL;
    (*env)->GetByteArrayRegion(env, request, 0, size, input);
    if ((*env)->ExceptionCheck(env)) {
        free(input);
        return NULL;
    }
    int length = 0;
    void *data = runMonitor(id, input, size, &length);
    free(input);
    jbyteArray result = (*env)->NewByteArray(env, length);
    if (result) (*env)->SetByteArrayRegion(env, result, 0, length, data);
    free(data);
    return result;
}

JNIEXPORT void JNICALL
Java_io_github_travismills82_resetwatch_NativeMonitor_cancel(JNIEnv *env, jobject self,
                                                             jlong id) {
    stopMonitor(id);
}
