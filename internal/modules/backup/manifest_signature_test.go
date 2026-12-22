package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Allinost/go-backend-core/internal/services/storage"
	"github.com/stretchr/testify/require"
)

const testSigningMasterKeyHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func newSignedBackupService(t *testing.T, keyHex string) (*Service, storage.Storage) {
	t.Helper()
	store := storage.NewMemoryStore()
	svc := NewService(chattyAdapter(), store, newMemoryJobStore())
	require.NoError(t, svc.SetManifestSigningKeyHex(keyHex))
	return svc, store
}

func exportManifestForTest(t *testing.T, svc *Service) (*ExportManifest, *Job) {
	t.Helper()
	ctx := context.Background()
	job, err := svc.CreateExportJob(ctx, &ExportReq{Modules: []string{"asset", "auth"}}, "tester")
	require.NoError(t, err)
	require.NoError(t, svc.ExecuteJob(ctx, job.ID))
	saved, err := svc.GetJob(ctx, job.ID)
	require.NoError(t, err)
	require.Equal(t, StatusSuccess, saved.Status, saved.Error)
	var manifest ExportManifest
	require.NoError(t, json.Unmarshal(saved.Report, &manifest))
	return &manifest, saved
}

func uploadManifestForTest(t *testing.T, store storage.Storage, key string, manifest *ExportManifest) {
	t.Helper()
	raw, err := json.MarshalIndent(manifest, "", "  ")
	require.NoError(t, err)
	_, err = store.Upload(context.Background(), key, bytes.NewReader(raw))
	require.NoError(t, err)
}

func TestManifestSignatureExportAndDryRun(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSignedBackupService(t, testSigningMasterKeyHex)
	manifest, saved := exportManifestForTest(t, svc)
	require.Equal(t, ManifestSignatureAlgHMACSHA256, manifest.SignatureAlg)
	require.Len(t, manifest.Signature, 64)
	verified, err := verifyManifest(svc.signingKey, manifest)
	require.NoError(t, err)
	require.True(t, verified)

	dry, err := svc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: saved.ManifestKey}, "tester")
	require.NoError(t, err)
	require.True(t, dry.Report.OK)
	require.True(t, dry.Report.SignatureVerified)
	require.True(t, dry.Report.ChecksumVerified)
}

func TestDryRunRejectsTamperedSignedManifest(t *testing.T) {
	ctx := context.Background()
	svc, store := newSignedBackupService(t, testSigningMasterKeyHex)
	original, _ := exportManifestForTest(t, svc)
	raw, err := json.Marshal(original)
	require.NoError(t, err)

	cases := []struct {
		name   string
		mutate func(m *ExportManifest)
	}{
		{"total_rows 被篡改", func(m *ExportManifest) { m.TotalRows++ }},
		{"data_key 被篡改", func(m *ExportManifest) { m.DataKey = "backup/exports/99/data.json" }},
		{"表 sha256 被篡改", func(m *ExportManifest) { m.Tables[0].SHA256 = strings.Repeat("0", 64) }},
		{"表 columns 被篡改", func(m *ExportManifest) { m.Tables[0].Columns = []string{"id"} }},
		{"module summary sha256 被篡改", func(m *ExportManifest) {
			m.ModuleSummaries[0].SHA256 = strings.Repeat("f", 64)
		}},
		{"created_by 被篡改", func(m *ExportManifest) { m.CreatedBy = "attacker" }},
		{"签名本身被篡改", func(m *ExportManifest) { m.Signature = strings.Repeat("0", 64) }},
		{"不支持的签名算法", func(m *ExportManifest) { m.SignatureAlg = "none" }},
	}
	for i, tc := range cases {
		var manifest ExportManifest
		require.NoError(t, json.Unmarshal(raw, &manifest))
		tc.mutate(&manifest)
		key := fmt.Sprintf("backup/exports/%d/manifest.json", 100+i)
		uploadManifestForTest(t, store, key, &manifest)
		_, err := svc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: key}, "tester")
		require.Error(t, err, tc.name)
		require.True(t, errors.Is(err, ErrManifestInvalid), "%s: %v", tc.name, err)
		require.Contains(t, err.Error(), "签名", tc.name)
	}

	// 配置了签名密钥时，缺失签名必须拒绝。
	var missing ExportManifest
	require.NoError(t, json.Unmarshal(raw, &missing))
	missing.Signature = ""
	missing.SignatureAlg = ""
	uploadManifestForTest(t, store, "backup/exports/200/manifest.json", &missing)
	_, err = svc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: "backup/exports/200/manifest.json"}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrManifestInvalid))
	require.Contains(t, err.Error(), "缺少完整性签名")
}

func TestManifestSignatureLegacyCompatibility(t *testing.T) {
	ctx := context.Background()
	// 未配置密钥：导出无签名，dry-run 兼容旧无签名 manifest。
	legacySvc, legacyStore := newSignedBackupService(t, "")
	legacyManifest, legacyJob := exportManifestForTest(t, legacySvc)
	require.Empty(t, legacyManifest.Signature)
	require.Empty(t, legacyManifest.SignatureAlg)
	dry, err := legacySvc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: legacyJob.ManifestKey}, "tester")
	require.NoError(t, err)
	require.True(t, dry.Report.OK)
	require.False(t, dry.Report.SignatureVerified)

	// 服务端配置密钥后，旧无签名 manifest 必须拒绝（需重新导出或离线补签）。
	signedSvc := NewService(chattyAdapter(), legacyStore, newMemoryJobStore())
	require.NoError(t, signedSvc.SetManifestSigningKeyHex(testSigningMasterKeyHex))
	_, err = signedSvc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: legacyJob.ManifestKey}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrManifestInvalid))
	require.Contains(t, err.Error(), "签名")

	// 已签名 manifest 在未配置密钥的服务端无法验签，必须拒绝而不是静默放行。
	signedManifest, signedJob := exportManifestForTest(t, signedSvc)
	require.NotEmpty(t, signedManifest.Signature)
	noKeySvc := NewService(chattyAdapter(), legacyStore, newMemoryJobStore())
	_, err = noKeySvc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: signedJob.ManifestKey}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrManifestInvalid))
	require.Contains(t, err.Error(), "无法校验")

	// 空 signature_alg 视为默认 hmac-sha256，签名仍可校验（容忍旧/精简字段）。
	var relaxed = *signedManifest
	relaxed.SignatureAlg = ""
	verified, err := verifyManifest(signedSvc.signingKey, &relaxed)
	require.NoError(t, err)
	require.True(t, verified)
}

func TestDeriveManifestSigningKeyValidation(t *testing.T) {
	key, err := deriveManifestSigningKey("")
	require.NoError(t, err)
	require.Nil(t, key)

	key, err = deriveManifestSigningKey(testSigningMasterKeyHex)
	require.NoError(t, err)
	require.Len(t, key, 32)

	_, err = deriveManifestSigningKey("not-hex")
	require.Error(t, err)
	_, err = deriveManifestSigningKey("abcd")
	require.Error(t, err)
	require.Contains(t, err.Error(), "32 字节")
}
