package xiaomi

import (
	"strings"

	"github.com/Qedr1/rtc2rec/pkg/core"
	"github.com/Qedr1/rtc2rec/pkg/xiaomi/legacy"
	"github.com/Qedr1/rtc2rec/pkg/xiaomi/miss"
)

func Dial(rawURL string) (core.Producer, error) {
	// Format: xiaomi/miss
	if strings.Contains(rawURL, "vendor") {
		return miss.Dial(rawURL)
	}

	// Format: xiaomi/legacy
	return legacy.Dial(rawURL)
}

func IsLegacy(model string) bool {
	return legacy.Supported(model)
}
