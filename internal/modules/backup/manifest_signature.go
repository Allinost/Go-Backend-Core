package backup

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	// ManifestSignatureAlgHMACSHA256 manifest 完整性签名算法。
	ManifestSignatureAlgHMACSHA256 = "hmac-sha256"

	manifestSigningKeyLabel = "backup-export/manifest-signing/v1"
)

// deriveManifestSigningKey 从服务端主密钥派生 manifest 签名密钥。
// 使用 HMAC(masterKey, label) 做域分离，避免与 AES-GCM 字段加密直接复用同一用途的密钥材料。
// 主密钥为空时返回 nil, nil（保持向后兼容：不签名）；格式非法时返回错误。
func deriveManifestSigningKey(masterKeyHex string) ([]byte, error) {
	raw := strings.TrimSpace(masterKeyHex)
	if raw == "" {
		return nil, nil
	}
	return deriveManifestSigningKeyValue("crypto.master_key_hex", raw)
}

// deriveManifestSigningKeyValue 按同一域分离 label 从指定主密钥派生 manifest 签名密钥。
// 错误信息只包含配置字段名（旧密钥含版本号），不输出密钥内容。
func deriveManifestSigningKeyValue(field, rawHex string) ([]byte, error) {
	masterKey, err := hex.DecodeString(rawHex)
	if err != nil {
		return nil, fmt.Errorf("%s 不是合法十六进制", field)
	}
	if len(masterKey) != 32 {
		return nil, fmt.Errorf("%s 必须为 32 字节（64 个十六进制字符），实际 %d 字节", field, len(masterKey))
	}
	mac := hmac.New(sha256.New, masterKey)
	mac.Write([]byte(manifestSigningKeyLabel))
	return mac.Sum(nil), nil
}

// manifestSigningPayload 生成用于签名的规范化 manifest 字节。
// 签名覆盖除 signature / signature_alg 外的全部结构字段；Go json.Marshal 对结构体字段顺序稳定，
// 切片顺序在导出与校验前均由既有逻辑校验/排序。
func manifestSigningPayload(manifest *ExportManifest) ([]byte, error) {
	if manifest == nil {
		return nil, fmt.Errorf("manifest 为空")
	}
	canonical := *manifest
	canonical.Signature = ""
	canonical.SignatureAlg = ""
	return json.Marshal(&canonical)
}

func computeManifestSignature(signingKey []byte, manifest *ExportManifest) (string, error) {
	payload, err := manifestSigningPayload(manifest)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, signingKey)
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func signManifest(signingKey []byte, manifest *ExportManifest) error {
	if len(signingKey) == 0 || manifest == nil {
		return nil
	}
	manifest.SignatureAlg = ManifestSignatureAlgHMACSHA256
	manifest.Signature = ""
	signature, err := computeManifestSignature(signingKey, manifest)
	if err != nil {
		return err
	}
	manifest.Signature = signature
	return nil
}

// verifyManifest 校验 manifest 完整性签名（仅使用当前签名密钥）。
// 兼容策略：
//   - 服务端未配置签名密钥：接受旧的无签名 manifest；已签名 manifest 因无法验签而拒绝。
//   - 服务端已配置签名密钥：manifest 必须带合法签名，缺失、算法不支持或签名不匹配均拒绝。
func verifyManifest(signingKey []byte, manifest *ExportManifest) (verified bool, err error) {
	return verifyManifestWithKeys(signingKey, nil, manifest)
}

// verifyManifestWithKeys 依次尝试当前签名密钥与旧密钥（crypto.old_keys 派生）校验 manifest。
// 任一密钥匹配即通过；全部不匹配返回签名校验失败错误。旧密钥仅用于验签，不用于新导出签名。
func verifyManifestWithKeys(signingKey []byte, oldSigningKeys [][]byte, manifest *ExportManifest) (verified bool, err error) {
	if manifest == nil {
		return false, fmt.Errorf("manifest 为空")
	}
	signature := strings.TrimSpace(manifest.Signature)
	hasSignature := signature != ""
	if len(signingKey) == 0 {
		if hasSignature {
			return false, fmt.Errorf("manifest 已签名，但服务端未配置签名密钥，无法校验")
		}
		return false, nil
	}
	if !hasSignature {
		return false, fmt.Errorf("manifest 缺少完整性签名")
	}
	alg := strings.TrimSpace(manifest.SignatureAlg)
	if alg != "" && !strings.EqualFold(alg, ManifestSignatureAlgHMACSHA256) {
		return false, fmt.Errorf("不支持的 manifest 签名算法 %s", alg)
	}
	actual, err := hex.DecodeString(signature)
	if err != nil || len(actual) != sha256.Size {
		return false, fmt.Errorf("manifest 签名格式非法")
	}
	candidates := make([][]byte, 0, 1+len(oldSigningKeys))
	candidates = append(candidates, signingKey)
	for _, oldKey := range oldSigningKeys {
		if len(oldKey) > 0 {
			candidates = append(candidates, oldKey)
		}
	}
	for _, candidate := range candidates {
		expectedHex, err := computeManifestSignature(candidate, manifest)
		if err != nil {
			return false, fmt.Errorf("计算 manifest 签名失败: %w", err)
		}
		expected, err := hex.DecodeString(expectedHex)
		if err != nil {
			return false, fmt.Errorf("计算 manifest 签名失败: %w", err)
		}
		if hmac.Equal(actual, expected) {
			return true, nil
		}
	}
	return false, fmt.Errorf("manifest 签名校验失败（内容可能被篡改）")
}
