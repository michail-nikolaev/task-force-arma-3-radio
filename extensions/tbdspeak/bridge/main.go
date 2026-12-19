// Command bridge is TFAR's Arma 3 extension for TBDSpeak, built as
// tbdspeak_bridge_x64.dll, and a dumb bridge: the strings the addon would hand
// to "task_force_radio_pipe" callExtension for TeamSpeak it hands to
// "tbdspeak_bridge" instead, and this DLL forwards them verbatim to the TBDSpeak
// client over the extension link (../extlink) and returns whatever the client
// answers.
//
// It parses nothing but its own setEndpoint command. An extension DLL is the one
// part of the chain that cannot change without a BattlEye whitelist pass, so
// everything that will ever need changing (what the verbs mean, what to answer)
// lives in the client. See ../README.md.
package main

/*
#include <stdlib.h>

// extcb is Arma's extension callback: int (*)(name, function, data). Arma
// hands it to RVExtensionRegisterCallback once, and it may be called from any
// thread. The shim exists because Go cannot call a C function pointer directly.
typedef int (*extcb)(char const *name, char const *function, char const *data);
static int callExtCb(extcb f, char const *name, char const *function, char const *data) {
	return f(name, function, data);
}
*/
import "C"

import "unsafe"

// ext is the one bridge instance; the DLL is loaded once per Arma process.
var ext = newLink()

// The sizes and counts below are C.uint because that is what Arma passes:
// "unsigned int outputSize", "unsigned int argc". They were declared size_t
// and int, which on x64 read the upper half of a register the caller only
// promised the lower half of.

// outputBuf is Arma's reply buffer as a slice, or nil when there is none to
// write to.
func outputBuf(output *C.char, outputSize C.uint) []byte {
	if output == nil || outputSize == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(output)), int(outputSize))
}

//export RVExtensionVersion
func RVExtensionVersion(output *C.char, outputSize C.uint) {
	defer func() {
		if r := recover(); r != nil {
			logPanic("RVExtensionVersion", r)
		}
	}()
	writeOutputBytes(outputBuf(output, outputSize), version)
}

//export RVExtension
func RVExtension(output *C.char, outputSize C.uint, input *C.char) {
	reply := guard("RVExtension", notConnected, func() string {
		return ext.transact(C.GoString(input))
	})
	writeGuarded(output, outputSize, reply)
}

//export RVExtensionArgs
func RVExtensionArgs(output *C.char, outputSize C.uint, function *C.char, argv **C.char, argc C.uint) C.int {
	code := 1 // what a panic leaves
	reply := guard("RVExtensionArgs", notConnected, func() string {
		var args []string
		if argv != nil && argc > 0 && argc <= maxArgs {
			args = make([]string, 0, int(argc))
			for _, p := range unsafe.Slice(argv, int(argc)) {
				args = append(args, C.GoString(p))
			}
		}
		var reply string
		reply, code = ext.transactArgs(C.GoString(function), args)
		return reply
	})
	writeGuarded(output, outputSize, reply)
	return C.int(code)
}

// writeGuarded writes a reply into Arma's buffer; a fault while doing so is
// logged and the buffer left as it was.
func writeGuarded(output *C.char, outputSize C.uint, reply string) {
	defer func() {
		if r := recover(); r != nil {
			logPanic("the reply buffer", r)
		}
	}()
	writeOutputBytes(outputBuf(output, outputSize), reply)
}

//export RVExtensionRegisterCallback
func RVExtensionRegisterCallback(fn C.extcb) {
	defer func() {
		if r := recover(); r != nil {
			logPanic("RVExtensionRegisterCallback", r)
		}
	}()
	if fn == nil {
		ext.setCallback(nil)
		return
	}
	ext.setCallback(func(name, function, data string) (rc int) {
		defer func() {
			if r := recover(); r != nil {
				logPanic("the extension callback", r)
				rc = -1
			}
		}()
		cn, cf, cd := C.CString(name), C.CString(function), C.CString(data)
		defer C.free(unsafe.Pointer(cn))
		defer C.free(unsafe.Pointer(cf))
		defer C.free(unsafe.Pointer(cd))
		return int(C.callExtCb(fn, cn, cf, cd))
	})
}

func main() {}
