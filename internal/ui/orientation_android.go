//go:build android

package ui

/*
#include <jni.h>
#include <stdint.h>

static int xoboardSetRequestedOrientation(uintptr_t envPtr, uintptr_t activityPtr, int orientation) {
	if (envPtr == 0 || activityPtr == 0) {
		return -1;
	}
	JNIEnv *env = (JNIEnv *)envPtr;
	jobject activity = (jobject)activityPtr;
	jclass cls = (*env)->GetObjectClass(env, activity);
	if (cls == 0) {
		return -2;
	}
	jmethodID mid = (*env)->GetMethodID(env, cls, "setRequestedOrientation", "(I)V");
	if (mid == 0) {
		(*env)->ExceptionClear(env);
		(*env)->DeleteLocalRef(env, cls);
		return -3;
	}
	(*env)->CallVoidMethod(env, activity, mid, (jint)orientation);
	if ((*env)->ExceptionCheck(env)) {
		(*env)->ExceptionClear(env);
		(*env)->DeleteLocalRef(env, cls);
		return -4;
	}
	(*env)->DeleteLocalRef(env, cls);
	return 0;
}
*/
import "C"

import (
	"log"

	"fyne.io/fyne/v2"
	fyneDriver "fyne.io/fyne/v2/driver"
)

func requestWindowOrientation(win fyne.Window, orientation int) {
	if win == nil {
		return
	}
	native, ok := win.(fyneDriver.NativeWindow)
	if !ok {
		return
	}
	native.RunNative(func(context any) {
		android, ok := context.(*fyneDriver.AndroidWindowContext)
		if !ok || android == nil {
			return
		}
		if rc := C.xoboardSetRequestedOrientation(C.uintptr_t(android.Env), C.uintptr_t(android.Ctx), C.int(orientation)); rc != 0 {
			log.Printf("orientation: request %d failed (%d)", orientation, int(rc))
		}
	})
}
