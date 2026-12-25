package main

import "testing"

func TestExhaustiveGaps(t *testing.T) {
	count := map[string]int{
		"string": 5, "code": 3, "meta": 4, "valueless": 3,
		"valueless:dateTime": 2, "valueless:string": 1,
	}
	complete := map[string]int{
		"string": 3, "meta:string": 2, "code": 3, "meta:code": 0,
		"valueless:dateTime": 2, "valueless:string": 1,
	}
	if gaps := exhaustiveGaps(count, complete); len(gaps) != 0 {
		t.Errorf("complete coverage gave gaps: %v", gaps)
	}
	missingValueless := map[string]int{
		"string": 3, "meta:string": 2, "code": 3,
		"valueless:dateTime": 1, "valueless:string": 1,
	}
	if gaps := exhaustiveGaps(count, missingValueless); len(gaps) != 1 {
		t.Errorf("one valueless:dateTime place missing gave %v, want one gap", gaps)
	}
	missingPlain := map[string]int{
		"string": 3, "meta:string": 1, "code": 3,
		"valueless:dateTime": 2, "valueless:string": 1,
	}
	if gaps := exhaustiveGaps(count, missingPlain); len(gaps) != 1 {
		t.Errorf("one plain string place missing gave %v, want one gap", gaps)
	}
}
