package store

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestOptionalUnmarshal(t *testing.T) {
	var req struct {
		DueDate Optional[string] `json:"due_date"`
		Count   Optional[int64]  `json:"count"`
		Title   Optional[string] `json:"title"`
	}
	if err := json.Unmarshal([]byte(`{"due_date":null,"count":7}`), &req); err != nil {
		t.Fatal(err)
	}
	if !req.DueDate.Set || req.DueDate.Value != nil {
		t.Fatalf("null must be set and nil: %+v", req.DueDate)
	}
	if !req.Count.Set || req.Count.Value == nil || *req.Count.Value != 7 {
		t.Fatalf("value: %+v", req.Count)
	}
	if req.Title.Set {
		t.Fatal("absent field must not be set")
	}
}

func TestInsertAt(t *testing.T) {
	ids := []int64{1, 2, 3}
	cases := []struct {
		index int
		want  []int64
	}{
		{0, []int64{9, 1, 2, 3}},
		{1, []int64{1, 9, 2, 3}},
		{3, []int64{1, 2, 3, 9}},
		{10, []int64{1, 2, 3, 9}},
		{-1, []int64{9, 1, 2, 3}},
	}
	for _, c := range cases {
		if got := InsertAt(ids, 9, c.index); !reflect.DeepEqual(got, c.want) {
			t.Errorf("index %d: got %v want %v", c.index, got, c.want)
		}
	}
	if !reflect.DeepEqual(ids, []int64{1, 2, 3}) {
		t.Fatal("input slice was modified")
	}
}
