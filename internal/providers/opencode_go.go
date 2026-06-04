package providers

import (
	"fmt"
	"io"
	"net/http"
	"strings"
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
	url := fmt.Sprintf("https://opencode.ai/workspace/%s/go", o.workspaceId)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}

	o.addHeaders(req)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode > 400 {
		return nil, fmt.Errorf("error level code")
	}

	v, ok := resp.Header["Content-Type"]
	if !ok || len(v) == 0 {
		return nil, fmt.Errorf("content-type header missing")
	}

	if !strings.HasPrefix(v[0], "text/html") {
		return nil, fmt.Errorf("content type is not text/html, got: %s", v[0])
	}

	resBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("could not read response body %v", err)
	}

	return resBody, nil

}

func (o *OpencodeGo) addHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cookie", fmt.Sprintf("auth=%s", o.authCookie))
}
