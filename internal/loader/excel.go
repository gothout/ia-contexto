package loader

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

func loadExcel(path, title string) (*Document, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var sections []string
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil {
			return nil, fmt.Errorf("sheet %q: %w", sheet, err)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "# Sheet: %s\n", sheet)
		for i, row := range rows {
			fmt.Fprintf(&b, "row %d: %s\n", i+1, strings.Join(row, " | "))
		}
		sections = append(sections, b.String())
	}
	return &Document{Source: path, Title: title, Sections: sections}, nil
}
