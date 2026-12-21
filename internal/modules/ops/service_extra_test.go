package ops

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/Allinost/go-backend-core/internal/services/storage"
)

func TestMemoryStoreFileOperations(t *testing.T) {
	ctx := context.Background()
	store := storage.NewMemoryStore()
	svc := NewService(nil, "bucket", store, "files.example.test", false, nil)

	info, err := svc.UploadFile(ctx, "food/recipes/a.txt", strings.NewReader("hello"), "text/plain")
	if err != nil {
		t.Fatalf("UploadFile: %v", err)
	}
	if info.Size != 5 {
		t.Fatalf("expected size 5, got %d", info.Size)
	}

	detail, err := svc.GetFileInfo(ctx, "food/recipes/a.txt")
	if err != nil || detail == nil || detail.Size != 5 {
		t.Fatalf("GetFileInfo: %+v, %v", detail, err)
	}
	if _, err := svc.GetFileInfo(ctx, "missing.txt"); err != ErrFileNotFound {
		t.Fatalf("expected ErrFileNotFound, got %v", err)
	}

	if _, err := svc.GetSignedURL(ctx, "missing.txt", 0); err != ErrFileNotFound {
		t.Fatalf("expected ErrFileNotFound, got %v", err)
	}

	reader, fi, err := svc.DownloadFile(ctx, "food/recipes/a.txt")
	if err != nil || fi == nil {
		t.Fatalf("DownloadFile: %+v, %v", fi, err)
	}
	body, _ := io.ReadAll(reader)
	_ = reader.Close()
	if string(body) != "hello" {
		t.Fatalf("unexpected download body: %q", string(body))
	}

	files, err := svc.ListAllFiles(ctx)
	if err != nil || len(files) != 1 {
		t.Fatalf("ListAllFiles: %+v, %v", files, err)
	}

	batch, err := svc.BatchDeleteFiles(ctx, []string{"food/recipes/a.txt", "missing.txt"})
	if err != nil {
		t.Fatalf("BatchDeleteFiles: %v", err)
	}
	if batch.SuccessCount != 1 || batch.FailCount != 1 || len(batch.FailedPaths) != 1 {
		t.Fatalf("unexpected batch result: %+v", batch)
	}
}

func TestHostServiceCreateValidation(t *testing.T) {
	svc := NewHostService(nil, nil, false, "")
	ctx := context.Background()

	cases := []CreateHostReq{
		{Name: "", Role: HostRoleHost, Address: "10.0.0.1"},
		{Name: "UATPROD-主机", Role: "bad", Address: "10.0.0.1"},
		{Name: "UATPROD-主机", Role: HostRoleHost, Environment: "bad", Address: "10.0.0.1"},
		{Name: "UATPROD-主机", Role: HostRoleHost, Address: ""},
		{Name: "UATPROD-主机", Role: HostRoleHost, Address: "10.0.0.1", SSHPort: 70000},
		{Name: "UATPROD-主机", Role: HostRoleHost, Address: "10.0.0.1", AuthType: "token"},
	}
	for i, req := range cases {
		if _, err := svc.Create(ctx, &req, "tester"); err == nil {
			t.Fatalf("case %d should fail validation", i)
		}
	}

	if _, _, _, err := svc.List(ctx, &ListHostsReq{Role: "bad"}); err == nil {
		t.Fatal("invalid role filter should fail")
	}
	if _, _, _, err := svc.List(ctx, &ListHostsReq{Environment: "bad"}); err == nil {
		t.Fatal("invalid environment filter should fail")
	}
}

func TestMaintenanceStartRejectsInvalidMode(t *testing.T) {
	svc := NewMaintenanceService(nil)
	if _, err := svc.Start(context.Background(), &StartMaintenanceReq{Mode: "bad"}, "tester"); err != ErrInvalidMaintenanceMode {
		t.Fatalf("expected ErrInvalidMaintenanceMode, got %v", err)
	}
}
