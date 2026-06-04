package internal

import (
	"fmt"
	"regexp"
	"strconv"
)

type UsageWindow struct {
	Status       string  `json:"status"`
	UsagePercent float64 `json:"usagePercent"`
	ResetInSec   int     `json:"resetInSec"`
}

type PageData struct {
	RollingUsage       *UsageWindow `json:"rollingUsage"`
	WeeklyUsage        *UsageWindow `json:"weeklyUsage"`
	MonthlyUsageWindow *UsageWindow `json:"monthlyUsageWindow"`
}

func ExtractPageData(html string) (*PageData, error) {

	usageRe := regexp.MustCompile(`(rollingUsage|weeklyUsage|monthlyUsage):\$R\[\d+\]=\{status:"([^"]+)",resetInSec:(\d+),usagePercent:([0-9.]+)\}`)
	matches := usageRe.FindAllStringSubmatch(html, -1)

	if len(matches) == 0 {
		return nil, fmt.Errorf("no usage data found in HTML")
	}
	pageData := PageData{}

	for _, match := range matches {
		windowName := match[1]
		status := match[2]
		resetInSec, _ := strconv.Atoi(match[3])
		usagePercent, _ := strconv.ParseFloat(match[4], 64)

		usage := &UsageWindow{
			Status:       status,
			ResetInSec:   resetInSec,
			UsagePercent: usagePercent,
		}

		switch windowName {
		case "rollingUsage":
			pageData.RollingUsage = usage
		case "weeklyUsage":
			pageData.WeeklyUsage = usage
		case "monthlyUsage":
			pageData.MonthlyUsageWindow = usage
		}
	}

	return &pageData, nil
}
