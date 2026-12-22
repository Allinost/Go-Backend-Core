package browser

import (
	"sync"
	"testing"
)

func TestRemoteManagerMarkDoneIdempotent(t *testing.T) {
	mgr := NewRemoteManager("")
	session := &RemoteSession{
		Token: "token-1",
		Done:  make(chan struct{}),
	}
	mgr.sessions[session.Token] = session

	mgr.MarkDone(session.Token, &SessionResult{Success: true})
	// 重复调用不得重复 close(channel) 触发 panic，也不得覆盖首次结果
	mgr.MarkDone(session.Token, &SessionResult{Success: false, Error: "late"})

	select {
	case <-session.Done:
	default:
		t.Fatal("MarkDone 后 Done 应关闭")
	}
	session.ResultMu.Lock()
	result := session.Result
	session.ResultMu.Unlock()
	if result == nil || !result.Success || result.Error != "" {
		t.Fatalf("重复 MarkDone 不应覆盖首次结果：%+v", result)
	}
}

func TestRemoteManagerMarkDoneConcurrent(t *testing.T) {
	mgr := NewRemoteManager("")
	session := &RemoteSession{
		Token: "token-concurrent",
		Done:  make(chan struct{}),
	}
	mgr.sessions[session.Token] = session

	const workers = 64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			mgr.MarkDone(session.Token, &SessionResult{Success: i%2 == 0, Error: "concurrent"})
		}(i)
	}
	close(start)
	wg.Wait()

	select {
	case <-session.Done:
	default:
		t.Fatal("并发 MarkDone 后 Done 应关闭")
	}
	session.ResultMu.Lock()
	result := session.Result
	session.ResultMu.Unlock()
	if result == nil {
		t.Fatal("并发 MarkDone 后 Result 不能为空")
	}
	// 关闭后 Result 应保持稳定，可被其他 goroutine 安全读取
	session.ResultMu.Lock()
	again := session.Result
	session.ResultMu.Unlock()
	if again != result {
		t.Fatalf("Result 在被读取时应保持稳定：%p vs %p", result, again)
	}
}

func TestRemoteManagerMarkDoneUnknownToken(t *testing.T) {
	mgr := NewRemoteManager("")
	done := make(chan struct{})
	mgr.sessions["token-1"] = &RemoteSession{Token: "token-1", Done: done}

	mgr.MarkDone("missing", &SessionResult{Success: true})

	select {
	case <-done:
		t.Fatal("未知 token 不应关闭已有会话")
	default:
	}
}
