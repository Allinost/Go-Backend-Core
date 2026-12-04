package ia

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// StatementToCSV 将同花顺/券商导出的 CSV、GBK 文本、TSV 或 XLSX 转为 UTF-8 CSV。
// 旧版二进制 .xls 无法直接解析，会返回明确错误，提示另存为 xlsx/csv。
func StatementToCSV(filename string, data []byte) (string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if len(data) == 0 {
		return "", fmt.Errorf("文件为空")
	}
	// XLSX（zip）
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 3 && data[3] == 4 {
		return xlsxToCSV(data)
	}
	// 旧版二进制 XLS（OLE）
	if len(data) >= 4 && data[0] == 0xD0 && data[1] == 0xCF && data[2] == 0x11 && data[3] == 0xE0 {
		return "", fmt.Errorf("检测到旧版二进制 .xls，请在 Excel/WPS 中另存为 .xlsx 或 .csv 后再导入")
	}
	text, err := decodeStatementText(data)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".xls" || ext == ".txt" || ext == ".tsv" {
		if converted, ok := tsvToCSV(text); ok {
			return converted, nil
		}
	}
	return strings.TrimPrefix(text, "\uFEFF"), nil
}

func decodeStatementText(data []byte) (string, error) {
	if utf8.Valid(data) {
		return string(data), nil
	}
	decoded, err := simplifiedchinese.GBK.NewDecoder().Bytes(data)
	if err != nil {
		return "", fmt.Errorf("文件编码无法识别，请另存为 UTF-8 CSV")
	}
	return string(decoded), nil
}

func tsvToCSV(text string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || !strings.Contains(lines[0], "\t") || strings.Contains(lines[0], ",") {
		return "", false
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		_ = w.Write(strings.Split(line, "\t"))
	}
	w.Flush()
	return buf.String(), true
}

func xlsxToCSV(data []byte) (string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("读取 XLSX 失败: %w", err)
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return "", fmt.Errorf("XLSX 中没有工作表")
	}
	rows, err := f.GetRows(sheets[0])
	if err != nil {
		return "", fmt.Errorf("读取工作表失败: %w", err)
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		_ = w.Write(row)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", err
	}
	return buf.String(), nil
}
