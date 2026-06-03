package providers

import (
	"fmt"
	"io"
	"net/http"
)

type OpencodeGo struct {
	workspaceId string
	authCookie  string
}

func NewOpencodeGo(workspaceId, authCookie string) *OpencodeGo {
	return &OpencodeGo{
		workspaceId: workspaceId,
		authCookie:  authCookie,
	}
}

func (o *OpencodeGo) Name() string {
	return "opencode-go"
}

func (o *OpencodeGo) FetchUsage() ([]byte, error) {
	if o.workspaceId == "" || o.authCookie == "" {
		return nil, fmt.Errorf("workspaceId or authCookie is empty")
	}

	client := &http.Client{}
	url := fmt.Sprintf("https://opencode.ai/workspace/%s/billing", o.workspaceId)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cookie", fmt.Sprintf("auth=%s", o.authCookie))

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return io.ReadAll(resp.Body)
	}

	body, _ := io.ReadAll(resp.Body)
	return nil, fmt.Errorf("request failed: %s -> %d (%s)", url, resp.StatusCode, string(body))
}
