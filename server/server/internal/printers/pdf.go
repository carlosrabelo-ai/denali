package printers

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/carlosrabelo/denali/server/server/internal/job"
)

func writeDemoPDF(dir string, item job.Job, dest string, at time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	name := safePDFName(item.ID, item.Document)
	outPath := filepath.Join(dir, name)
	content := renderDemoPDF(item, dest, at)

	if err := os.WriteFile(outPath, content, 0o600); err != nil {
		return "", err
	}
	return outPath, nil
}

func safePDFName(id uint32, doc string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(doc), "\\", "/")
	base := filepath.Base(normalized)
	if base == "" || base == "." || base == ".." || base == "/" {
		base = "job"
	}

	var b strings.Builder
	for i := 0; i < len(base); i++ {
		c := base[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}

	clean := strings.Trim(b.String(), ".")
	if strings.HasSuffix(strings.ToLower(clean), ".pdf") {
		clean = clean[:len(clean)-4]
	}
	clean = strings.TrimRight(clean, "._-")
	if clean == "" {
		clean = "job"
	}
	return fmt.Sprintf("%d-%s.pdf", id, clean)
}

func pdfEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c > 0x7e {
			b.WriteByte(' ')
			continue
		}
		if c == '\\' || c == '(' || c == ')' {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

func renderDemoPDF(item job.Job, dest string, at time.Time) []byte {
	lines := []string{
		fmt.Sprintf("Job ID: %d", item.ID),
		fmt.Sprintf("Destination: %s", dest),
		fmt.Sprintf("Virtual Queue: %s", item.Printer),
		fmt.Sprintf("User: %s", item.User),
		fmt.Sprintf("Computer: %s", item.Machine),
		fmt.Sprintf("Document: %s", item.Document),
		fmt.Sprintf("Pages: %d", item.TotalPages),
		fmt.Sprintf("Released At: %s", at.Format("2006-01-02 15:04:05")),
	}

	var stream bytes.Buffer
	stream.WriteString("BT\n/F1 18 Tf\n54 730 Td\n(Denali Demo Print) Tj\n/F1 11 Tf\n0 -28 Td\n")
	for i, line := range lines {
		if i > 0 {
			stream.WriteString("0 -18 Td\n")
		}
		fmt.Fprintf(&stream, "(%s) Tj\n", pdfEscape(line))
	}
	stream.WriteString("ET")
	streamBytes := stream.Bytes()

	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(streamBytes), string(streamBytes)),
	}

	var doc bytes.Buffer
	doc.WriteString("%PDF-1.4\n")

	offsets := make([]int, len(objects)+1)
	for i, body := range objects {
		offsets[i+1] = doc.Len()
		fmt.Fprintf(&doc, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}

	xrefOffset := doc.Len()
	fmt.Fprintf(&doc, "xref\n0 %d\n", len(objects)+1)
	doc.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&doc, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&doc, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xrefOffset)

	return doc.Bytes()
}
