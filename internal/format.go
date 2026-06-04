package internal

import (
	"fmt"
	"time"
)

func FormatDuration(seconds int) string {
	d := time.Duration(seconds) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 24 {
		days := h / 24
		remainH := h % 24
		return fmt.Sprintf("%d days %d hours", days, remainH)
	}
	return fmt.Sprintf("%d hours %d minutes", h, m)
}
