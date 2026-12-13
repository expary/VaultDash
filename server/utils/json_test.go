package utils

import (
	"fmt"
	"testing"
)

func TestGetJSONKeys(t *testing.T) {
	var jsonStr = `
	{
		"Name": "test",
		"TableName": "test",
		"TemplateID": "test",
		"TemplateInfo": "test",
		"Limit": 0
}`
	keys, err := GetJSONKeys(jsonStr)
	if err != nil {
		t.Fatalf("GetJSONKeys failed: %v", err)
	}
	if len(keys) != 5 {
		t.Fatalf("GetJSONKeys length = %d, want 5", len(keys))
	}
	if keys[0] != "Name" {
		t.Fatalf("keys[0] = %s, want Name", keys[0])
	}
	if keys[1] != "TableName" {
		t.Fatalf("keys[1] = %s, want TableName", keys[1])
	}
	if keys[2] != "TemplateID" {
		t.Fatalf("keys[2] = %s, want TemplateID", keys[2])
	}
	if keys[3] != "TemplateInfo" {
		t.Fatalf("keys[3] = %s, want TemplateInfo", keys[3])
	}
	if keys[4] != "Limit" {
		t.Fatalf("keys[4] = %s, want Limit", keys[4])
	}

	fmt.Println(keys)
}
