package ingest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ledongthuc/pdf"
)

func ExtractText(path, filename string) ([]PageText, error) {
	extension := strings.ToLower(filepath.Ext(filename))
	switch extension {
	case ".txt", ".md":
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read text document")
		}
		if len(content) == 0 {
			return nil, fmt.Errorf("document is empty")
		}
		return []PageText{{PageNo: nil, Text: string(content)}}, nil
	case ".pdf":
		file, reader, err := pdf.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open PDF")
		}
		defer file.Close()
		if reader.NumPage() > 20 {
			return nil, fmt.Errorf("PDF exceeds 20-page limit")
		}
		pages := make([]PageText, 0, reader.NumPage())
		for pageNumber := 1; pageNumber <= reader.NumPage(); pageNumber++ {
			page := reader.Page(pageNumber)
			if page.V.IsNull() {
				continue
			}
			text, err := page.GetPlainText(nil)
			if err != nil {
				return nil, fmt.Errorf("extract PDF page")
			}
			number := int32(pageNumber)
			pages = append(pages, PageText{PageNo: &number, Text: text})
		}
		if len(pages) == 0 {
			return nil, fmt.Errorf("PDF contains no extractable text")
		}
		return pages, nil
	default:
		return nil, fmt.Errorf("unsupported document type")
	}
}

type PageText struct {
	PageNo *int32
	Text   string
}
