package internal

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type UsageWindow struct {
	UsagePercent float64 `json:"usagePercent"`
	ResetInSec   int     `json:"resetInSec"`
}

type BillingData struct {
	Balance            float64      `json:"balance"`
	MonthlyLimit       *int         `json:"monthlyLimit"`
	MonthlyUsage       *int         `json:"monthlyUsage"`
	ReloadAmount       int          `json:"reloadAmount"`
	ReloadTrigger      int          `json:"reloadTrigger"`
	PaymentMethodID    string       `json:"paymentMethodID"`
	PaymentMethodLast4 string       `json:"paymentMethodLast4"`
	CustomerID         string       `json:"customerID"`
	RollingUsage       *UsageWindow `json:"rollingUsage"`
	WeeklyUsage        *UsageWindow `json:"weeklyUsage"`
	MonthlyUsageWindow *UsageWindow `json:"monthlyUsageWindow"`
}

func GetH1FromHTML(html string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "Error while creating an new doc"
	}
	queryselection := doc.Find("h1").First()
	return queryselection.Text()
}

func parseUsageWindow(scriptContent string, windowName string) *UsageWindow {
	re := regexp.MustCompile(windowName + `:\$R\[\d+\]=\{status:"[^"]+",resetInSec:(\d+),usagePercent:([0-9.]+)\}`)
	match := re.FindStringSubmatch(scriptContent)
	if match == nil {
		return nil
	}

	var usage UsageWindow
	fmt.Sscanf(match[1], "%d", &usage.ResetInSec)
	fmt.Sscanf(match[2], "%f", &usage.UsagePercent)
	return &usage
}

func ExtractBillingData(html string) (*BillingData, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, fmt.Errorf("failed to parse HTML: %w", err)
	}

	var scriptContent string
	doc.Find("script").Each(func(i int, s *goquery.Selection) {
		text := s.Text()
		if strings.Contains(text, "lite.subscription.get") || strings.Contains(text, "rollingUsage") {
			scriptContent = text
		}
	})

	if scriptContent == "" {
		return nil, fmt.Errorf("no usage script found")
	}

	var billing BillingData

	billing.RollingUsage = parseUsageWindow(scriptContent, "rollingUsage")
	billing.WeeklyUsage = parseUsageWindow(scriptContent, "weeklyUsage")
	billing.MonthlyUsageWindow = parseUsageWindow(scriptContent, "monthlyUsage")

	re := regexp.MustCompile(`customerID:"([^"]+)",paymentMethodID:"([^"]+)",paymentMethodType:"([^"]+)",paymentMethodLast4:"(\d+)",balance:(\d+(?:\.\d+)?),reload:(\w+),reloadAmount:(\d+),reloadAmountMin:(\d+),reloadTrigger:(\d+),reloadTriggerMin:(\d+),monthlyLimit:(\w+),monthlyUsage:(\w+)`)
	match := re.FindStringSubmatch(scriptContent)

	if match != nil {
		billing.CustomerID = match[1]
		billing.PaymentMethodID = match[2]
		billing.PaymentMethodLast4 = match[4]
		fmt.Sscanf(match[5], "%f", &billing.Balance)
		fmt.Sscanf(match[7], "%d", &billing.ReloadAmount)
		fmt.Sscanf(match[9], "%d", &billing.ReloadTrigger)

		if match[11] != "null" {
			var val int
			fmt.Sscanf(match[11], "%d", &val)
			billing.MonthlyLimit = &val
		}
		if match[12] != "null" {
			var val int
			fmt.Sscanf(match[12], "%d", &val)
			billing.MonthlyUsage = &val
		}
	}

	return &billing, nil
}
