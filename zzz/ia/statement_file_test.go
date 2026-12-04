package ia

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestStatementToCSVXLSX(t *testing.T) {
	f := excelize.NewFile()
	require.NoError(t, f.SetSheetRow("Sheet1", "A1", &[]any{"成交日期", "买卖方向", "证券代码", "证券名称", "成交数量", "成交均价", "佣金", "印花税", "成交金额"}))
	require.NoError(t, f.SetSheetRow("Sheet1", "A2", &[]any{"2026-12-04", "证券买入", "000001", "平安银行", 100, 10.5, 5, 0, 1050}))
	buf, err := f.WriteToBuffer()
	require.NoError(t, err)
	text, err := StatementToCSV("同花顺交割单.xlsx", buf.Bytes())
	require.NoError(t, err)
	require.Contains(t, text, "成交日期")
	require.Contains(t, text, "证券买入")
	require.Contains(t, text, "000001")
}

func TestStatementToCSVGBKAndTSV(t *testing.T) {
	gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("成交日期,买卖方向,证券代码\n2026-12-04,证券买入,000001\n"))
	require.NoError(t, err)
	text, err := StatementToCSV("bohai.csv", gbk)
	require.NoError(t, err)
	require.Contains(t, text, "成交日期")

	tsv := "成交日期\t买卖方向\t证券代码\n2026-12-04\t证券卖出\t600000\n"
	converted, err := StatementToCSV("cicc.xls", []byte(tsv))
	require.NoError(t, err)
	require.Contains(t, converted, "成交日期,买卖方向,证券代码")
	require.False(t, strings.Contains(converted, "\t"))
}

func TestStatementToCSVBinaryXLSRejected(t *testing.T) {
	_, err := StatementToCSV("old.xls", []byte{0xD0, 0xCF, 0x11, 0xE0, 0x00})
	require.Error(t, err)
	require.Contains(t, err.Error(), "另存为")
}
