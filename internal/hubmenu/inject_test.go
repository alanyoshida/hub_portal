package hubmenu

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func inject(t *testing.T, page string, oneByte bool) string {
	t.Helper()
	var src io.Reader = strings.NewReader(page)
	if oneByte {
		src = iotest.OneByteReader(src)
	}
	out, err := io.ReadAll(newInjector(src))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestInjectionPoint(t *testing.T) {
	cases := []struct{ name, page, want string }{
		{"após head", "<!doctype html><html><head><title>x</title></head><body>oi</body></html>",
			"<!doctype html><html><head>" + Tag + "<title>x</title></head><body>oi</body></html>"},
		{"head com atributos e maiúsculas", "<HTML><HEAD lang=\"pt\"><TITLE>x</TITLE></HEAD><BODY></BODY>",
			"<HTML><HEAD lang=\"pt\">" + Tag + "<TITLE>x</TITLE></HEAD><BODY></BODY>"},
		{"header não é head", "<body><header>topo</header><p>x</p></body>",
			"<body><header>topo</header><p>x</p>" + Tag + "</body>"},
		{"sem head, antes de </body>", "<p>oi</p></BODY>", "<p>oi</p>" + Tag + "</BODY>"},
		{"sem nenhum, no fim", "<p>fragmento</p>", "<p>fragmento</p>" + Tag},
		{"vazio", "", Tag},
		{"uma vez só", "<head></head><body><head></head></body>", "<head>" + Tag + "</head><body><head></head></body>"},
		{"string de script depois do head", "<head><script>var s='</body>';</script></head><body></body>",
			"<head>" + Tag + "<script>var s='</body>';</script></head><body></body>"},
		{"página truncada em <head", "<html><head", "<html><head" + Tag},
		{"head sem > até o fim", "<html><head lang=pt", "<html>" + Tag + "<head lang=pt"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := inject(t, c.page, false); got != c.want {
				t.Fatalf("\nveio     %q\nesperava %q", got, c.want)
			}
			if got := inject(t, c.page, true); got != c.want {
				t.Fatalf("lendo de 1 em 1 byte:\nveio     %q\nesperava %q", got, c.want)
			}
		})
	}
}

// TestLargePageKeepsStreaming: bytes that cannot start a tag are handed out
// as they arrive.
func TestLargePageKeepsStreaming(t *testing.T) {
	pr, pw := io.Pipe()
	r := newInjector(pr)
	go pw.Write([]byte("<html><head><title>t</title></head><body>" + strings.Repeat("a", 1000)))
	buf := make([]byte, 4096)
	got := ""
	for !strings.Contains(got, strings.Repeat("a", 990)) {
		n, err := r.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		got += string(buf[:n])
	}
	if !strings.HasPrefix(got, "<html><head>"+Tag) {
		t.Fatalf("começo = %q", got[:60])
	}
	pw.Close()
	rest, _ := io.ReadAll(r)
	if !bytes.Equal(rest, []byte("aaaaaaaaaa")[:len(rest)]) {
		t.Fatalf("resto = %q", rest)
	}
}
