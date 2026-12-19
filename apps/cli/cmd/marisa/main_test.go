package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	dic := filepath.Join(t.TempDir(), "k.dic")
	var out bytes.Buffer
	if err := run([]string{"build", "-o", dic}, strings.NewReader("app\napple\napply\nbanana\n"), &out); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		in   string
		want string
	}{
		{[]string{"lookup", dic}, "apple\nnope\n", "\tapple\n-1\tnope\n"},
		{[]string{"prefixes", dic}, "applesauce\n", "\tapp\n"},
		{[]string{"predict", "-n", "2", dic}, "app\n", "\tapp\n"},
		{[]string{"stats", dic}, "", "keys: 4\n"},
	} {
		out.Reset()
		if err := run(c.args, strings.NewReader(c.in), &out); err != nil {
			t.Fatalf("%v: %v", c.args, err)
		}
		if !strings.Contains(out.String(), c.want) {
			t.Fatalf("%v: %q does not contain %q", c.args, out.String(), c.want)
		}
	}
	out.Reset()
	if err := run([]string{"dump", dic}, nil, &out); err != nil || strings.Count(out.String(), "\n") != 4 {
		t.Fatalf("dump: %v %q", err, out.String())
	}
	if err := run([]string{"key", dic}, strings.NewReader("9\n"), &out); err == nil {
		t.Fatal("key: bad ID accepted")
	}
}
