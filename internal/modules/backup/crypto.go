package backup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/scrypt"
)

const (
	encryptionSaltBytes = 16
	encryptionKeyBytes  = 32
	scryptN             = 1 << 15
	scryptR             = 8
	scryptP             = 1
)

// validateExportPassword 校验可选的备份加密密码。
func validateExportPassword(password string) (string, error) {
	p := strings.TrimSpace(password)
	if p == "" {
		return "", nil
	}
	if utf8.RuneCountInString(p) < 8 {
		return "", fmt.Errorf("%w: 加密密码至少需要 8 个字符", ErrInvalidRequest)
	}
	return p, nil
}

func deriveBackupKey(password string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, encryptionKeyBytes)
}

// encryptBackupArchive 使用 scrypt 派生密钥 + AES-256-GCM 加密归档数据。
// 输出格式：nonce || ciphertext；salt 以 base64 存入 manifest.encryption_salt。
func encryptBackupArchive(password string, plaintext []byte) ([]byte, string, error) {
	salt := make([]byte, encryptionSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return nil, "", fmt.Errorf("生成加密盐失败: %w", err)
	}
	key, err := deriveBackupKey(password, salt)
	if err != nil {
		return nil, "", fmt.Errorf("派生加密密钥失败: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, "", fmt.Errorf("初始化加密器失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, "", fmt.Errorf("初始化 GCM 失败: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, "", fmt.Errorf("生成加密 nonce 失败: %w", err)
	}
	sealed := gcm.Seal(nil, nonce, plaintext, nil)
	out := make([]byte, 0, len(nonce)+len(sealed))
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, base64.StdEncoding.EncodeToString(salt), nil
}

// decryptBackupArchive 解密 manifest 中标记为 encrypted 的归档。
func decryptBackupArchive(password, saltEncoded string, ciphertext []byte) ([]byte, error) {
	salt, err := base64.StdEncoding.DecodeString(strings.TrimSpace(saltEncoded))
	if err != nil || len(salt) != encryptionSaltBytes {
		return nil, fmt.Errorf("encryption_salt 非法")
	}
	key, err := deriveBackupKey(password, salt)
	if err != nil {
		return nil, fmt.Errorf("派生加密密钥失败: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("初始化加密器失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化 GCM 失败: %w", err)
	}
	if len(ciphertext) < gcm.NonceSize()+gcm.Overhead() {
		return nil, fmt.Errorf("加密归档长度非法")
	}
	nonce := ciphertext[:gcm.NonceSize()]
	plaintext, err := gcm.Open(nil, nonce, ciphertext[gcm.NonceSize():], nil)
	if err != nil {
		return nil, fmt.Errorf("解密失败（密码错误或归档被篡改）")
	}
	return plaintext, nil
}
