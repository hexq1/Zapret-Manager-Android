package main

import "testing"

func TestRoutePolicy(t *testing.T) {
	tests := []struct {
		uids []int
		ok   bool
	}{
		{[]int{2000}, true},
		{[]int{10001, 10411}, true},
		{[]int{1010392}, false},
		{[]int{0}, false},
		{[]int{1000}, false},
		{[]int{2000, 2000}, false},
		{[]int{-1}, false},
		{nil, false},
	}

	for _, tt := range tests {
		err := validatePolicy(RoutePolicy{UIDs: tt.uids})
		if (err == nil) != tt.ok {
			t.Fatalf("UIDs %v: unexpected result %v", tt.uids, err)
		}
	}
}
