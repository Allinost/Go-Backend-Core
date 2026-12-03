package asset

import "testing"

func TestCountable_Matrix(t *testing.T) {
	baseSubject := Subject{ID: 1, IncludeInStats: true}
	cases := []struct {
		name  string
		acc   Account
		subj  Subject
		scope Scope
		want  bool
	}{
		{"own-person", Account{Ownership: OwnershipOwn, IncludeInStats: true}, baseSubject, ScopePerson, true},
		{"own-family", Account{Ownership: OwnershipOwn, IncludeInStats: true}, baseSubject, ScopeFamily, true},
		{"own-account-hidden", Account{Ownership: OwnershipOwn, IncludeInStats: false}, baseSubject, ScopeFamily, false},
		{"joint-person", Account{Ownership: OwnershipJoint, IncludeInStats: true}, baseSubject, ScopePerson, false},
		{"joint-family", Account{Ownership: OwnershipJoint, IncludeInStats: true}, baseSubject, ScopeFamily, true},
		{"managed-person", Account{Ownership: OwnershipManaged, IncludeInStats: true}, baseSubject, ScopePerson, false},
		{"managed-include", Account{Ownership: OwnershipManaged, IncludeInStats: true}, baseSubject, ScopeIncludeManaged, true},
		{"third-party-include", Account{Ownership: OwnershipThirdParty, IncludeInStats: true}, baseSubject, ScopeIncludeManaged, true},
		{"subject-hidden", Account{Ownership: OwnershipOwn, IncludeInStats: true}, Subject{ID: 1, IncludeInStats: false}, ScopeFamily, false},
		{"subject-hidden-include", Account{Ownership: OwnershipOwn, IncludeInStats: true}, Subject{ID: 1, IncludeInStats: false}, ScopeIncludeHidden, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Countable(tc.acc, tc.subj, tc.scope); got != tc.want {
				t.Fatalf("Countable() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSubjectInTree(t *testing.T) {
	one, two := int64(1), int64(2)
	subjects := map[int64]Subject{
		1: {ID: 1},
		2: {ID: 2, ParentID: &one},
		3: {ID: 3, ParentID: &two},
		4: {ID: 4},
	}
	if !subjectInTree(subjects, 1, 3) {
		t.Fatal("3 should be descendant of 1")
	}
	if subjectInTree(subjects, 3, 1) {
		t.Fatal("1 should not be descendant of 3")
	}
	if subjectInTree(subjects, 1, 4) {
		t.Fatal("4 should not be descendant of 1")
	}
}
