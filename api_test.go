package tbapi

import (
	"reflect"
	"testing"
)

func TestParseStudentDataStudentId(t *testing.T) {
	tests := []struct {
		name     string
		page     string
		expected *int32
	}{
		{
			name:     "valid school_sid",
			page:     `<input name="first" value="Blair"><input name="school_sid" value="4166886">`,
			expected: int32Ptr(4166886),
		},
		{
			name:     "zero is kept as a real id",
			page:     `<input name="first" value="Blair"><input name="school_sid" value="0">`,
			expected: int32Ptr(0),
		},
		{
			name:     "empty school_sid",
			page:     `<input name="first" value="Blair"><input name="school_sid" value="">`,
			expected: nil,
		},
		{
			name:     "whitespace-only school_sid",
			page:     `<input name="first" value="Blair"><input name="school_sid" value="   ">`,
			expected: nil,
		},
		{
			name:     "missing school_sid",
			page:     `<input name="first" value="Blair">`,
			expected: nil,
		},
		{
			name:     "non-numeric school_sid",
			page:     `<input name="first" value="Blair"><input name="school_sid" value="A12345">`,
			expected: nil,
		},
		{
			name:     "school_sid too large for int32",
			page:     `<input name="first" value="Blair"><input name="school_sid" value="2147483648">`,
			expected: nil,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseStudentData(test.page)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got.StudentId, test.expected) {
				t.Errorf("StudentId got = %v, want %v", deref(got.StudentId), deref(test.expected))
			}
		})
	}
}

func deref(p *int32) any {
	if p == nil {
		return nil
	}
	return *p
}
