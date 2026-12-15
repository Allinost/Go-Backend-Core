package asset

import "time"

// ---------- 财务主体 ----------

const (
	SubjectTypePerson = "person"
	SubjectTypeFamily = "family"
	SubjectTypeOrg    = "org"
)

const (
	OwnershipOwn        = "own"
	OwnershipJoint      = "joint"
	OwnershipManaged    = "managed"
	OwnershipThirdParty = "third_party"
)

const (
	ShareScopePrivate   = "private"
	ShareScopeHousehold = "household"
	ShareScopeCustom    = "custom"
)

const (
	SubjectRoleOwner  = "owner"
	SubjectRoleEditor = "editor"
	SubjectRoleViewer = "viewer"
)

const (
	SharePermissionRead  = "read"
	SharePermissionWrite = "write"
)

// Scope 资产统计视图。
type Scope string

const (
	ScopePerson         Scope = "person"
	ScopeFamily         Scope = "family"
	ScopeIncludeManaged Scope = "include_managed"
	ScopeIncludeHidden  Scope = "include_hidden"
)

var validSubjectTypes = map[string]bool{
	SubjectTypePerson: true, SubjectTypeFamily: true, SubjectTypeOrg: true,
}
var validOwnerships = map[string]bool{
	OwnershipOwn: true, OwnershipJoint: true, OwnershipManaged: true, OwnershipThirdParty: true,
}
var validShareScopes = map[string]bool{
	ShareScopePrivate: true, ShareScopeHousehold: true, ShareScopeCustom: true,
}
var validSubjectRoles = map[string]bool{
	SubjectRoleOwner: true, SubjectRoleEditor: true, SubjectRoleViewer: true,
}
var validSharePermissions = map[string]bool{
	SharePermissionRead: true, SharePermissionWrite: true,
}

// Subject 财务主体（个人/家庭/组织）。
type Subject struct {
	ID             int64      `json:"id"`
	Name           string     `json:"name"`
	SubjectType    string     `json:"subject_type"`
	ParentID       *int64     `json:"parent_id,omitempty"`
	OwnerUserID    *int64     `json:"owner_user_id,omitempty"`
	Currency       string     `json:"currency"`
	IncludeInStats bool       `json:"include_in_stats"`
	SortOrder      int        `json:"sort_order"`
	Status         string     `json:"status"`
	Note           string     `json:"note"`
	Deleted        bool       `json:"deleted"`
	DeletedAt      *time.Time `json:"deleted_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// SubjectMember 主体成员。
type SubjectMember struct {
	ID        int64     `json:"id"`
	SubjectID int64     `json:"subject_id"`
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	Nickname  string    `json:"nickname"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// AccountShare 账户共享授权。
type AccountShare struct {
	ID         int64      `json:"id"`
	AccountID  int64      `json:"account_id"`
	SubjectID  int64      `json:"subject_id"`
	Permission string     `json:"permission"`
	GrantedBy  *int64     `json:"granted_by,omitempty"`
	ExpireAt   *time.Time `json:"expire_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type ListSubjectsReq struct {
	IncludeDeleted bool `form:"include_deleted"`
}

type CreateSubjectReq struct {
	Name           string `json:"name" binding:"required"`
	SubjectType    string `json:"subject_type"`
	ParentID       *int64 `json:"parent_id"`
	OwnerUserID    *int64 `json:"owner_user_id"`
	Currency       string `json:"currency"`
	IncludeInStats *bool  `json:"include_in_stats"`
	SortOrder      int    `json:"sort_order"`
	Status         string `json:"status"`
	Note           string `json:"note"`
}

type UpdateSubjectReq struct {
	Name           *string `json:"name"`
	SubjectType    *string `json:"subject_type"`
	ParentID       *int64  `json:"parent_id"`
	OwnerUserID    *int64  `json:"owner_user_id"`
	Currency       *string `json:"currency"`
	IncludeInStats *bool   `json:"include_in_stats"`
	SortOrder      *int    `json:"sort_order"`
	Status         *string `json:"status"`
	Note           *string `json:"note"`
}

type AddSubjectMemberReq struct {
	UserID int64  `json:"user_id" binding:"required"`
	Role   string `json:"role"`
}

type CreateAccountShareReq struct {
	SubjectID  int64  `json:"subject_id" binding:"required"`
	Permission string `json:"permission"`
	ExpireAt   string `json:"expire_at"`
}

// Countable 判断账户是否计入指定主体视图。统计口径只在这里实现一次。
func Countable(acc Account, subj Subject, scope Scope) bool {
	if acc.Ownership == OwnershipManaged || acc.Ownership == OwnershipThirdParty {
		return scope == ScopeIncludeManaged
	}
	if !acc.IncludeInStats {
		return false
	}
	if !subj.IncludeInStats && scope != ScopeIncludeHidden {
		return false
	}
	if acc.Ownership == OwnershipJoint && scope == ScopePerson {
		return false
	}
	return true
}
