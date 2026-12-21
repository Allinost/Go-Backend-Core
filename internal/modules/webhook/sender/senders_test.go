package sender

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestDingtalkSignedURL(t *testing.T) {
	signed, err := dingtalkSignedURL("https://oapi.dingtalk.com/robot/send?access_token=abc", "SECxyz", 1700000000000)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("access_token") != "abc" || q.Get("timestamp") != "1700000000000" || q.Get("sign") == "" {
		t.Fatalf("unexpected signed url: %s", signed)
	}
}

func TestFeishuSignDeterministic(t *testing.T) {
	a := feishuSign("secret", "1700000000")
	b := feishuSign("secret", "1700000000")
	c := feishuSign("other", "1700000000")
	if a == "" || a != b || a == c {
		t.Fatalf("unexpected feishu signatures: %q %q %q", a, b, c)
	}
}

func TestSendersDoNotPanicOnInvalidURL(t *testing.T) {
	cfg := &Config{URL: "http://exa mple.com", TimeoutMS: 100}
	msg := &Message{Title: "t", Content: "c"}
	for _, snd := range []Sender{&FeishuSender{}, &DingtalkSender{}, &WecomSender{}, &GitHubSender{}, &GenericSender{}} {
		code, _, err := snd.Send(context.Background(), cfg, msg)
		if err == nil || code != 0 {
			t.Fatalf("%T should return error for invalid URL, got code=%d err=%v", snd, code, err)
		}
	}
}

func TestSenderPostsToTestServer(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ts.Close()
	code, body, err := (&GenericSender{}).Send(context.Background(), &Config{URL: ts.URL, TimeoutMS: 2000}, &Message{Title: "t", Content: "c"})
	if err != nil || code != 200 || body == "" {
		t.Fatalf("unexpected result code=%d body=%q err=%v", code, body, err)
	}
}
