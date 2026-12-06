package event

import (
	"strings"
	"testing"
)

const metaLine = `{"kind":"meta","package":"p","version":"1.0.0","run":1,"home":"/home/sandbox","app_dir":"/home/sandbox/app"}`

func TestReadValid(t *testing.T) {
	log, err := Read(strings.NewReader(metaLine+"\n"+
		`{"seq":1,"kind":"exec","phase":"install","pid":10,"ppid":1,"binary":"/bin/sh"}`+"\n\n"+
		`{"seq":2,"kind":"open","phase":"install","pid":10,"path":"/tmp/x","mode":"write"}`+"\n"), "t.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if log.Meta.Package != "p" || len(log.Events) != 2 {
		t.Errorf("got %+v", log)
	}
}

func TestReadRejects(t *testing.T) {
	cases := map[string]string{
		"missing meta":         `{"seq":1,"kind":"exec","phase":"install","binary":"/bin/sh"}`,
		"meta without home":    `{"kind":"meta","package":"p","version":"1","app_dir":"/a"}`,
		"typo in field name":   metaLine + "\n" + `{"seq":1,"kind":"open","phase":"install","pth":"/x","mode":"read"}`,
		"unknown kind":         metaLine + "\n" + `{"seq":1,"kind":"mmap","phase":"install"}`,
		"unknown phase":        metaLine + "\n" + `{"seq":1,"kind":"exec","phase":"build","binary":"/bin/sh"}`,
		"bad open mode":        metaLine + "\n" + `{"seq":1,"kind":"open","phase":"install","path":"/x","mode":"rw"}`,
		"seq goes backwards":   metaLine + "\n" + `{"seq":2,"kind":"exec","phase":"install","binary":"/a"}` + "\n" + `{"seq":2,"kind":"exec","phase":"install","binary":"/b"}`,
		"connect without port": metaLine + "\n" + `{"seq":1,"kind":"connect","phase":"install","addr":"1.2.3.4"}`,
		"empty":                "",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Read(strings.NewReader(in), "t.jsonl"); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
