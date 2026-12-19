package api

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vantaloom/hub/internal/auth"
)

func TestIssueCommentsAndJSONScreenshotUpload(t *testing.T) {
	s, st := newRegisterTestServer(t, &recordingMailer{})
	hash, _ := auth.HashPassword("StrongPass123")
	user, err := st.CreateUser("Alice", "alice@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := st.CreateUser("Admin", "admin@qq.com", hash)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetUserAdmin(admin.ID, true)
	userTok, _ := auth.GenerateToken(user.ID)
	adminTok, _ := auth.GenerateToken(admin.ID)

	createRec, createOut := doAuthedJSON(t, s, http.MethodPost, "/api/issues", userTok, map[string]any{
		"title": "拓扑连线偶发断开", "type": "bug", "content": "macOS 端跨跳板连接几分钟后断开。",
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create issue got %d: %s", createRec.Code, createRec.Body.String())
	}
	issueID := createOut["issue"].(map[string]any)["id"].(string)

	machineToken, err := auth.GenerateMachineToken(admin.ID, "device-a")
	if err != nil {
		t.Fatal(err)
	}
	own, err := st.CreateIssueFrom(admin.ID, "device-a", "A", "bug", "device report")
	if err != nil {
		t.Fatal(err)
	}
	other, err := st.CreateIssueFrom(admin.ID, "device-b", "B", "bug", "device report")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{issueID, other.ID} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec, _ := doAuthedJSON(t, s, method, "/api/issues/"+id+"/comments", machineToken, map[string]any{"content": "reply"})
			if rec.Code != http.StatusForbidden {
				t.Fatalf("machine %s on another issue got %d", method, rec.Code)
			}
		}
	}
	rec, out := doAuthedJSON(t, s, http.MethodPost, "/api/issues/"+own.ID+"/comments", machineToken, map[string]any{"content": "reply"})
	if rec.Code != http.StatusCreated || out["comment"].(map[string]any)["admin"] == true {
		t.Fatalf("expected ordinary machine comment, got %d %v", rec.Code, out)
	}

	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	imgRec, imgOut := doAuthedJSON(t, s, http.MethodPost, "/api/issues/"+issueID+"/images", userTok, map[string]any{
		"filename": "screen.png", "mime": "image/png", "dataBase64": base64.StdEncoding.EncodeToString(png),
	})
	if imgRec.Code != http.StatusCreated {
		t.Fatalf("json screenshot upload got %d: %s", imgRec.Code, imgRec.Body.String())
	}
	imageID := imgOut["image"].(map[string]any)["id"].(string)

	replyRec, _ := doAuthedJSON(t, s, http.MethodPost, "/api/issues/"+issueID+"/comments", userTok, map[string]any{
		"content": "补充：断开前 RTT 会突然升高。",
	})
	if replyRec.Code != http.StatusCreated {
		t.Fatalf("user comment got %d: %s", replyRec.Code, replyRec.Body.String())
	}
	adminRec, _ := doAuthedJSON(t, s, http.MethodPost, "/api/issues/"+issueID+"/comments", adminTok, map[string]any{
		"content": "已收到，正在按跳板链路排查。",
	})
	if adminRec.Code != http.StatusCreated {
		t.Fatalf("admin comment got %d: %s", adminRec.Code, adminRec.Body.String())
	}

	listRec, listOut := doAuthedJSON(t, s, http.MethodGet, "/api/issues/"+issueID+"/comments", userTok, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list comments got %d", listRec.Code)
	}
	comments := listOut["comments"].([]any)
	if len(comments) != 2 {
		t.Fatalf("expected 2 comments, got %v", comments)
	}
	if comments[1].(map[string]any)["admin"] != true {
		t.Fatalf("expected second comment to be marked admin, got %v", comments[1])
	}

	dlReq := httptest.NewRequest(http.MethodGet, "/api/issues/"+issueID+"/images/"+imageID, nil)
	dlReq.Header.Set("Authorization", "Bearer "+userTok)
	dlRec := httptest.NewRecorder()
	s.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK || dlRec.Header().Get("Content-Type") != "image/png" || dlRec.Body.Len() != len(png) {
		t.Fatalf("serve issue image got code=%d ct=%q len=%d", dlRec.Code, dlRec.Header().Get("Content-Type"), dlRec.Body.Len())
	}
}
