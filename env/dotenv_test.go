package env

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	src := "\ufeff# commentaar\n" +
		"\n" +
		"A=1\r\n" +
		"export B = twee \n" +
		"C: drie\n" +
		"D=waarde # commentaar\n" +
		"E=geen#commentaar\n" +
		"F='letterlijk \\n # blijft'\n" +
		"G=\"regel1\\nregel2\\t\\\"x\\\"\\\\ \\q\" # na quote\n" +
		"H=\"over\n" +
		"meer regels\"\n" +
		"I=\n" +
		"J=https://example.org/pad?x=1\n"

	got, err := parse(src)
	if err != nil {
		t.Fatal(err)
	}

	want := [][2]string{
		{"A", "1"},
		{"B", "twee"},
		{"C", "drie"},
		{"D", "waarde"},
		{"E", "geen#commentaar"},
		{"F", `letterlijk \n # blijft`},
		{"G", "regel1\nregel2\t\"x\"\\ \\q"},
		{"H", "over\nmeer regels"},
		{"I", ""},
		{"J", "https://example.org/pad?x=1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parse =\n%q\nwant\n%q", got, want)
	}
}

func TestParseErrors(t *testing.T) {
	for _, src := range []string{
		"GEEN_WAARDE\n",
		"=leeg\n",
		"MET SPATIE=x\n",
		"A='open\n",
		"A=\"open\nnog steeds\n",
	} {
		if _, err := parse(src); err == nil {
			t.Errorf("parse(%q) = nil, want fout", src)
		}
	}
}
