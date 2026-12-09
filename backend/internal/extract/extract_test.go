package extract_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/tanguy/mydata/backend/internal/extract"
)

const plain = "text/plain; charset=utf-8"

func TestPlainTextIsItsOwnText(t *testing.T) {
	in := "Please find attached the invoice.\nThanks, Zoë\n"
	got, ok := extract.Text(plain, []byte(in))
	if !ok || got != in {
		t.Errorf("Text = %q, %v; want %q, true", got, ok, in)
	}
}

func TestEmptyTextIsText(t *testing.T) {
	got, ok := extract.Text(plain, nil)
	if !ok || got != "" {
		t.Errorf("Text(empty) = %q, %v; want \"\", true", got, ok)
	}
}

func TestUTF8ByteOrderMarkIsDropped(t *testing.T) {
	got, ok := extract.Text(plain, []byte("\xef\xbb\xbfinvoice"))
	if !ok || got != "invoice" {
		t.Errorf("Text = %q, %v; want \"invoice\", true", got, ok)
	}
}

func TestLatin1FallsBackToWindows1252(t *testing.T) {
	// http.DetectContentType calls this text/plain; charset=utf-8, but it is
	// Latin-1: "café crème – 10€" (0x96 en dash and 0x80 euro in cp1252).
	got, ok := extract.Text(plain, []byte("caf\xe9 cr\xe8me \x96 10\x80"))
	if want := "café crème – 10€"; !ok || got != want {
		t.Errorf("Text = %q, %v; want %q, true", got, ok, want)
	}
}

func TestUTF16WithBOMIsDecoded(t *testing.T) {
	le := []byte{0xff, 0xfe, 'h', 0, 0xe9, 0, 'l', 0, 'l', 0, 'o', 0}
	if got, ok := extract.Text("text/plain; charset=utf-16le", le); !ok || got != "héllo" {
		t.Errorf("Text(utf-16le) = %q, %v; want \"héllo\", true", got, ok)
	}
	be := []byte{0xfe, 0xff, 0, 'h', 0, 0xe9, 0, 'l', 0, 'l', 0, 'o'}
	if got, ok := extract.Text("text/plain; charset=utf-16be", be); !ok || got != "héllo" {
		t.Errorf("Text(utf-16be) = %q, %v; want \"héllo\", true", got, ok)
	}
}

func TestTheTextIsAlwaysValidUTF8(t *testing.T) {
	for _, in := range [][]byte{
		[]byte("ok \xff\xfe\xfd broken"),
		[]byte("half a rune \xe2\x82"),
		{0x81, 0x8d, 0x8f, 0x90, 0x9d}, // undefined in cp1252
	} {
		got, ok := extract.Text(plain, in)
		if !ok || !utf8.ValidString(got) {
			t.Errorf("Text(%q) = %q, %v; want valid UTF-8 text", in, got, ok)
		}
	}
}

func TestBinaryTypesHaveNoText(t *testing.T) {
	for _, ct := range []string{"application/octet-stream", "image/png", "application/pdf", "application/zip", ""} {
		if got, ok := extract.Text(ct, []byte("an invoice in a binary")); ok || got != "" {
			t.Errorf("Text(%q) = %q, %v; want no text", ct, got, ok)
		}
	}
}

func TestContentOverMaxSizeHasNoText(t *testing.T) {
	at := []byte(strings.Repeat("a", extract.MaxSize))
	if _, ok := extract.Text(plain, at); !ok {
		t.Errorf("Text(MaxSize bytes) has no text, want it indexed")
	}
	if got, ok := extract.Text(plain, append(at, 'b')); ok || got != "" {
		t.Errorf("Text(MaxSize+1 bytes) = %d bytes, %v; want no text", len(got), ok)
	}
}
