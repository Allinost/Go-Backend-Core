package asset

import "fmt"

const (
	ErrParam                 = 44001
	ErrCategoryNotFound      = 44002
	ErrAccountNotFound       = 44003
	ErrItemNotFound          = 44004
	ErrLedgerNotFound        = 44005
	ErrInvalidType           = 44006
	ErrInvalidAmount         = 44007
	ErrInvalidDate           = 44008
	ErrSubjectNotFound       = 44009
	ErrSubjectCycle          = 44010
	ErrSubjectHasChildren    = 44011
	ErrSubjectHasAccounts    = 44012
	ErrInvalidParentSubject  = 44013
	ErrSubjectMemberNotFound = 44014
	ErrShareNotFound         = 44015
	ErrJournalNotFound       = 44016
	ErrJournalUnbalanced     = 44017
	ErrMissingFxRate         = 44018
	ErrJournalVoided         = 44019
	ErrTrashNotFound         = 44020
	ErrFxSyncFailed          = 44021
	ErrLinkedAccountCycle    = 44022
	ErrBudgetNotFound        = 44023
	ErrRuleNotFound          = 44024
	ErrPolicyNotFound        = 44025
	ErrPremiumNotFound       = 44026
	ErrReminderNotFound      = 44027
	ErrAccountHasPostings    = 44028
	ErrAccountLinked         = 44029
	ErrSystemAccount         = 44030
	ErrBudgetGroupNotFound   = 44031
	ErrForbidden             = 44032
)

var errMessages = map[int]string{
	ErrParam:                 "参数错误",
	ErrCategoryNotFound:      "资产分类不存在",
	ErrAccountNotFound:       "资产账户不存在",
	ErrItemNotFound:          "资产条目不存在",
	ErrLedgerNotFound:        "资产流水不存在",
	ErrInvalidType:           "类型非法",
	ErrInvalidAmount:         "金额非法",
	ErrInvalidDate:           "日期格式应为 YYYY-MM-DD",
	ErrSubjectNotFound:       "财务主体不存在",
	ErrSubjectCycle:          "主体层级不能形成环",
	ErrSubjectHasChildren:    "主体仍有子主体",
	ErrSubjectHasAccounts:    "主体仍有账户",
	ErrInvalidParentSubject:  "父主体非法",
	ErrSubjectMemberNotFound: "主体成员不存在",
	ErrShareNotFound:         "账户共享授权不存在",
	ErrJournalNotFound:       "记账凭证不存在",
	ErrJournalUnbalanced:     "凭证借贷不平衡",
	ErrMissingFxRate:         "缺少汇率",
	ErrJournalVoided:         "凭证已作废",
	ErrTrashNotFound:         "回收站条目不存在",
	ErrFxSyncFailed:          "汇率同步失败",
	ErrLinkedAccountCycle:    "资金链账户不能形成环",
	ErrBudgetNotFound:        "预算不存在",
	ErrRuleNotFound:          "分类规则不存在",
	ErrPolicyNotFound:        "保单不存在",
	ErrPremiumNotFound:       "缴费期次不存在",
	ErrReminderNotFound:      "提醒不存在",
	ErrAccountHasPostings:    "账户已有分录，不能删除",
	ErrAccountLinked:         "账户被资金链引用，不能删除",
	ErrSystemAccount:         "系统科目不能删除",
	ErrBudgetGroupNotFound:   "预算组不存在",
	ErrForbidden:             "无权访问该账户、凭证或流水",
}

type AssetError struct {
	Code   int
	Detail string
}

func (e *AssetError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("[%d] %s: %s", e.Code, errMessages[e.Code], e.Detail)
	}
	return fmt.Sprintf("[%d] %s", e.Code, errMessages[e.Code])
}
func (e *AssetError) Message() string { return errMessages[e.Code] }

func newErr(code int) *AssetError { return &AssetError{Code: code} }
func newErrDetail(code int, detail string) *AssetError {
	return &AssetError{Code: code, Detail: detail}
}
