package jsoncheck

import "testing"

// TestObject distinguishes numbers and escaped strings from JSON syntax,
// counts every array independently and rejects duplicate decoded keys.
func TestObject(t *testing.T) {
	for _, test := range []struct {
		body  string
		valid bool
	}{
		{`{"number":-1.2E+7,"text":"[\",]"}`, true},
		{`{"items":[[0,1],[{},2]]}`, true},
		{`{"items":[[0,1,2],{}]}`, false},
		{`{"x":0,"\u0078":1}`, false},
		{`{"a":{"x":0,"x":2}}`, false},
		{`{"a":1}{}`, false},
		{`[1,2]`, false},
		{`{"a":null,}`, false},
		{"{\"a\":\"\xff\"}", false},
	} {
		if ok := Object([]byte(test.body), 64, 2); ok != test.valid {
			t.Errorf("validation of %q = %t", test.body, ok)
		}
	}
	input := []byte(`{"a":[0,1],"b":"\""}`)
	if !Object(input, 7, 2) || Object(input, 6, 2) {
		t.Error("token budget must count one token per key, primitive and collection")
	}
}
