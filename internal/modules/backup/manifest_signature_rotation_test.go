package backup

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Allinost/go-backend-core/internal/services/storage"
	"github.com/stretchr/testify/require"
)

const (
	testOldSigningMasterKeyHex   = "1111111111111111111111111111111111111111111111111111111111111111"
	testOtherSigningMasterKeyHex = "2222222222222222222222222222222222222222222222222222222222222222"
	testNewSigningMasterKeyHex   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func TestManifestSignatureRotationWithOldKeys(t *testing.T) {
	ctx := context.Background()
	store := storage.NewMemoryStore()

	// 旧服务端使用旧密钥导出并签名。
	oldSvc := NewService(chattyAdapter(), store, newMemoryJobStore())
	require.NoError(t, oldSvc.SetManifestSigningKeyHex(testOldSigningMasterKeyHex))
	oldManifest, oldJob := exportManifestForTest(t, oldSvc)
	require.Equal(t, ManifestSignatureAlgHMACSHA256, oldManifest.SignatureAlg)
	require.Len(t, oldManifest.Signature, 64)

	// 新服务端：current=新密钥，old_keys 中保留旧密钥（另一个无关旧密钥排在前面，验证顺序遍历）。
	newSvc := NewService(chattyAdapter(), store, newMemoryJobStore())
	require.NoError(t, newSvc.SetManifestSigningKeys(testNewSigningMasterKeyHex, map[int]string{
		1: testOtherSigningMasterKeyHex,
		2: testOldSigningMasterKeyHex,
	}))

	// 旧签名 manifest 通过旧密钥验签；新导出仅使用当前密钥签名。
	dryOld, err := newSvc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: oldJob.ManifestKey}, "tester")
	require.NoError(t, err)
	require.True(t, dryOld.Report.OK)
	require.True(t, dryOld.Report.SignatureVerified)
	require.True(t, dryOld.Report.ChecksumVerified)

	newManifest, newJob := exportManifestForTest(t, newSvc)
	require.Equal(t, ManifestSignatureAlgHMACSHA256, newManifest.SignatureAlg)
	oldDerived, err := deriveManifestSigningKey(testOldSigningMasterKeyHex)
	require.NoError(t, err)
	newDerived, err := deriveManifestSigningKey(testNewSigningMasterKeyHex)
	require.NoError(t, err)
	oldSignature, err := computeManifestSignature(oldDerived, newManifest)
	require.NoError(t, err)
	newSignature, err := computeManifestSignature(newDerived, newManifest)
	require.NoError(t, err)
	require.Equal(t, newSignature, newManifest.Signature)
	require.NotEqual(t, oldSignature, newManifest.Signature)

	dryNew, err := newSvc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: newJob.ManifestKey}, "tester")
	require.NoError(t, err)
	require.True(t, dryNew.Report.OK)
	require.True(t, dryNew.Report.SignatureVerified)

	// 未配置 old_keys 时，旧密钥签名 manifest 必须拒绝。
	newOnlySvc := NewService(chattyAdapter(), store, newMemoryJobStore())
	require.NoError(t, newOnlySvc.SetManifestSigningKeys(testNewSigningMasterKeyHex, nil))
	_, err = newOnlySvc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: oldJob.ManifestKey}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrManifestInvalid))
	require.Contains(t, err.Error(), "签名")

	// 篡改后当前密钥与旧密钥均拒绝。
	var tampered ExportManifest
	raw, err := json.Marshal(oldManifest)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &tampered))
	tampered.TotalRows++
	uploadManifestForTest(t, store, "backup/exports/900/manifest.json", &tampered)
	_, err = newSvc.DryRunRestore(ctx, &RestoreDryRunReq{ManifestKey: "backup/exports/900/manifest.json"}, "tester")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrManifestInvalid))
	require.Contains(t, err.Error(), "签名")
	verified, err := verifyManifestWithKeys(newDerived, [][]byte{oldDerived}, &tampered)
	require.Error(t, err)
	require.False(t, verified)
}

func TestManifestSigningOldKeysValidation(t *testing.T) {
	svc := NewService(chattyAdapter(), storage.NewMemoryStore(), newMemoryJobStore())

	// 非法 hex：错误包含版本号，不包含密钥明文。
	invalidHexKey := "zz-not-hex-secret-material-0123456789"
	err := svc.SetManifestSigningKeys(testNewSigningMasterKeyHex, map[int]string{3: invalidHexKey})
	require.Error(t, err)
	require.Contains(t, err.Error(), "crypto.old_keys[3]")
	require.Contains(t, err.Error(), "十六进制")
	require.NotContains(t, err.Error(), invalidHexKey)
	require.NotContains(t, err.Error(), "secret-material")

	// 长度非法：错误包含版本号与长度要求，不包含密钥明文。
	shortKey := strings.Repeat("ab", 16)
	err = svc.SetManifestSigningKeys(testNewSigningMasterKeyHex, map[int]string{5: shortKey})
	require.Error(t, err)
	require.Contains(t, err.Error(), "crypto.old_keys[5]")
	require.Contains(t, err.Error(), "32 字节")
	require.NotContains(t, err.Error(), shortKey)

	// 空值旧密钥拒绝。
	err = svc.SetManifestSigningKeys(testNewSigningMasterKeyHex, map[int]string{4: "   "})
	require.Error(t, err)
	require.Contains(t, err.Error(), "crypto.old_keys[4]")
	require.Contains(t, err.Error(), "不能为空")

	// 校验失败不修改已有配置。
	require.Nil(t, svc.signingKey)
	require.Empty(t, svc.oldSigningKeys)
	require.NoError(t, svc.SetManifestSigningKeys(testNewSigningMasterKeyHex, map[int]string{1: testOldSigningMasterKeyHex}))
	require.NotEmpty(t, svc.oldSigningKeys)
	err = svc.SetManifestSigningKeys(testNewSigningMasterKeyHex, map[int]string{7: "bad"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "crypto.old_keys[7]")
	require.NotEmpty(t, svc.signingKey)
	require.Len(t, svc.oldSigningKeys, 1)
}

func TestManifestSigningCurrentKeyRequiredForOldKeys(t *testing.T) {
	svc := NewService(chattyAdapter(), storage.NewMemoryStore(), newMemoryJobStore())

	err := svc.SetManifestSigningKeys("", map[int]string{1: testOldSigningMasterKeyHex})
	require.Error(t, err)
	require.Contains(t, err.Error(), "crypto.old_keys")
	require.Contains(t, err.Error(), "master_key_hex")
	require.NotContains(t, err.Error(), testOldSigningMasterKeyHex)
	require.Nil(t, svc.signingKey)
	require.Empty(t, svc.oldSigningKeys)

	// 未配置当前密钥时允许完全空配置（兼容旧无签名 manifest）。
	require.NoError(t, svc.SetManifestSigningKeys("", nil))
	require.Nil(t, svc.signingKey)
	require.Empty(t, svc.oldSigningKeys)

	// 即使绕过配置校验传入旧密钥，当前密钥为空也不得使用旧密钥验签。
	oldDerived, err := deriveManifestSigningKey(testOldSigningMasterKeyHex)
	require.NoError(t, err)
	signedManifest := &ExportManifest{SignatureAlg: ManifestSignatureAlgHMACSHA256, Signature: strings.Repeat("a", 64)}
	verified, err := verifyManifestWithKeys(nil, [][]byte{oldDerived}, signedManifest)
	require.Error(t, err)
	require.False(t, verified)
	require.Contains(t, err.Error(), "无法校验")
}
