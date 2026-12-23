//go:build android

package main

/*
#include <jni.h>
#include <stdlib.h>

static jsize arrayLen(JNIEnv *env, jbyteArray a) { return a ? (*env)->GetArrayLength(env, a) : 0; }
static void arrayRead(JNIEnv *env, jbyteArray a, jsize n, void *to) { (*env)->GetByteArrayRegion(env, a, 0, n, (jbyte*)to); }
static jbyteArray arrayNew(JNIEnv *env, void *from, jsize n) {
	jbyteArray a = (*env)->NewByteArray(env, n);
	if (a && n) (*env)->SetByteArrayRegion(env, a, 0, n, (jbyte*)from);
	return a;
}
*/
import "C"

import (
	"unsafe"

	"netease-music-mygo/mobile/kernel/core"
)

func read(env *C.JNIEnv, a C.jbyteArray) []byte {
	n := C.arrayLen(env, a)
	if n == 0 {
		return nil
	}
	b := make([]byte, int(n))
	C.arrayRead(env, a, n, unsafe.Pointer(&b[0]))
	return b
}

func write(env *C.JNIEnv, b []byte) C.jbyteArray {
	if len(b) == 0 {
		return C.arrayNew(env, nil, 0)
	}
	return C.arrayNew(env, unsafe.Pointer(&b[0]), C.jsize(len(b)))
}

//export Java_com_denistang_mygomusic_Kernel_nativeSetup
func Java_com_denistang_mygomusic_Kernel_nativeSetup(env *C.JNIEnv, _ C.jclass, dir, cache, key C.jbyteArray) C.jint {
	in, err := core.Setup(string(read(env, dir)), string(read(env, cache)), read(env, key))
	switch {
	case err != nil:
		return -1
	case in:
		return 1
	}
	return 0
}

//export Java_com_denistang_mygomusic_Kernel_nativeCall
func Java_com_denistang_mygomusic_Kernel_nativeCall(env *C.JNIEnv, _ C.jclass, method, args C.jbyteArray) C.jbyteArray {
	return write(env, core.Call(string(read(env, method)), read(env, args)))
}
