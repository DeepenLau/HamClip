//go:build darwin

package platform

import (
	"context"
	"os"
	"testing"
)

func TestRecognizeTextReadsChineseAndEnglish(t *testing.T) {
	image, err := os.ReadFile("testdata/invoice.png")
	if err != nil {
		t.Fatal(err)
	}
	got, err := RecognizeText(context.Background(), image)
	if err != nil {
		t.Fatal(err)
	}
	if want := "季度发票汇总\nInvoice total 1280"; got != want {
		t.Errorf("RecognizeText = %q, want %q", got, want)
	}
	if _, err := RecognizeText(context.Background(), []byte("not an image")); err == nil {
		t.Error("RecognizeText accepted bytes that are no image")
	}
}
