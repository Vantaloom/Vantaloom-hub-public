package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// 云空间里的插件工程面板：父页面（带 cookie）换钥匙；面板 iframe 的请求不带 cookie、
// 跨站、Origin: null，经 /__panel/<钥匙>/ 只能打到机器上的面板令牌路径。
func TestCloudSpacePanelChannel(t *testing.T) {
	_, _, cs := setupCloudSpace(t, restReply(200, "text/html", "<html>panel</html>"))
	cookie := launchAndExchange(t, cs)

	// 没有 cookie 换不到钥匙。
	if resp, err := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, spacePanelBasePath, "")); err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("panel-base without cookie: %v %v", err, resp)
	}
	resp, err := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, spacePanelBasePath, cookie))
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("panel-base: %v %v", err, resp)
	}
	var got struct {
		Base string `json:"base"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&got)
	resp.Body.Close()
	if !strings.HasPrefix(got.Base, spacePanelPrefix) || len(got.Base) != len(spacePanelPrefix)+32 {
		t.Fatalf("base = %q", got.Base)
	}
	// 同一个会话再问一次拿到同一把（父页面每开一次面板都会问）。
	again, _ := http.DefaultClient.Do(spaceRequest(t, cs, http.MethodGet, spacePanelBasePath, cookie))
	var got2 struct {
		Base string `json:"base"`
	}
	_ = json.NewDecoder(again.Body).Decode(&got2)
	again.Body.Close()
	if got2.Base != got.Base {
		t.Fatalf("key not stable: %q vs %q", got.Base, got2.Base)
	}

	token := strings.Repeat("ab", 16)
	panelPath := got.Base + "/api/local/plugin-panels/t/" + token + "/index.html"
	req := spaceRequest(t, cs, http.MethodPost, panelPath+"?x=1", "")
	req.Header.Set("Origin", "null")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	panelResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(panelResp.Body)
	panelResp.Body.Close()
	if panelResp.StatusCode != 200 || !strings.Contains(string(body), "panel") {
		t.Fatalf("panel request: %d %s", panelResp.StatusCode, body)
	}
	select {
	case rf := <-cs.machine.reqs:
		if rf.Path != "/api/local/plugin-panels/t/"+token+"/index.html" || rf.Query != "x=1" {
			t.Fatalf("machine got %q ? %q", rf.Path, rf.Query)
		}
		if header(rf, "X-Vantaloom-Cloud-Space-User") != cs.userID {
			t.Fatal("panel requests must carry the session's identity")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("machine never saw the panel request")
	}

	// 钥匙只开面板令牌路径：别的机器路径一律 404，坏钥匙 401。
	for path, want := range map[string]int{
		got.Base + "/v1/agent/conversations":                                              http.StatusNotFound,
		got.Base + "/v1/plugin-panels/t/short/":                                           http.StatusNotFound,
		got.Base + "/v1/plugin-panels/t/" + token + "/../../hub":                          http.StatusNotFound,
		spacePanelPrefix + strings.Repeat("0", 32) + "/v1/plugin-panels/t/" + token + "/": http.StatusUnauthorized,
	} {
		r := spaceRequest(t, cs, http.MethodGet, path, "")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s = %d, want %d", path, res.StatusCode, want)
		}
	}
}
