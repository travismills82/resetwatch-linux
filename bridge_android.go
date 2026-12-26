package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"sync"
	_ "time/tzdata"
	"unsafe"
)

var phone = handsetEngine{newPoller: NewFeedPoller}
var activeRequests sync.Map

//export runMonitor
func runMonitor(id C.longlong, input unsafe.Pointer, size C.int, length *C.int) unsafe.Pointer {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	activeRequests.Store(id, cancel)
	defer activeRequests.Delete(id)
	data := phone.request(ctx, C.GoBytes(input, size))
	*length = C.int(len(data))
	return C.CBytes(data)
}

//export stopMonitor
func stopMonitor(id C.longlong) {
	if cancel, ok := activeRequests.Load(id); ok {
		cancel.(context.CancelFunc)()
	}
}

func main() {}
