package sheets

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"

	"google.golang.org/api/option"
	googlesheets "google.golang.org/api/sheets/v4"
)

// ExportCSVToSheet reads the CSV at csvPath and exports all rows to a new
// sheet tab named sheetName in the spreadsheet identified by spreadsheetID.
// credFile is the path to a Google Service Account JSON credentials file.
// If the sheet tab already exists, the export writes over its data.
func ExportCSVToSheet(ctx context.Context, credFile, spreadsheetID, sheetName, csvPath string) error {
	srv, err := googlesheets.NewService(ctx, option.WithCredentialsFile(credFile))
	if err != nil {
		return fmt.Errorf("criando serviço Sheets: %w", err)
	}

	f, err := os.Open(csvPath)
	if err != nil {
		return fmt.Errorf("abrindo csv: %w", err)
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return fmt.Errorf("lendo csv: %w", err)
	}

	if len(rows) == 0 {
		return fmt.Errorf("csv vazio")
	}

	// Attempt to create a new sheet tab; ignore error if it already exists.
	addReq := &googlesheets.Request{
		AddSheet: &googlesheets.AddSheetRequest{
			Properties: &googlesheets.SheetProperties{Title: sheetName},
		},
	}
	_, _ = srv.Spreadsheets.BatchUpdate(spreadsheetID, &googlesheets.BatchUpdateSpreadsheetRequest{
		Requests: []*googlesheets.Request{addReq},
	}).Context(ctx).Do()

	// Convert CSV rows to [][]interface{} for the Sheets API.
	values := make([][]interface{}, len(rows))
	for i, row := range rows {
		iRow := make([]interface{}, len(row))
		for j, cell := range row {
			iRow[j] = cell
		}
		values[i] = iRow
	}

	vr := &googlesheets.ValueRange{Values: values}
	_, err = srv.Spreadsheets.Values.
		Update(spreadsheetID, sheetName+"!A1", vr).
		ValueInputOption("RAW").
		Context(ctx).
		Do()
	if err != nil {
		return fmt.Errorf("escrevendo na planilha: %w", err)
	}

	return nil
}
