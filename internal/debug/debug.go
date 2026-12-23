package debug

import (
	"github.com/Qedr1/rtc2rec/internal/api"
)

func Init() {
	api.HandleFunc("api/stack", stackHandler)
}
