package accounting

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

const maxAccountExportRows = 10_000

const (
	accountExportCSV  = "csv"
	accountExportXLSX = "xlsx"
)

func (service *Service) ExportAccounts(
	ctx context.Context,
	companyID, search, accountType, status string,
) ([]Account, error) {
	search, accountType, status, err := normalizeAccountFilters(
		companyID, search, accountType, status,
	)
	if err != nil {
		return nil, err
	}
	accounts, err := service.store.ListAccounts(
		ctx, companyID, nil, search, accountType, status, maxAccountExportRows+1,
	)
	if err != nil {
		return nil, err
	}
	if len(accounts) > maxAccountExportRows {
		return nil, ErrExportTooLarge
	}
	return accounts, nil
}

func encodeAccountExport(accounts []Account, format string) ([]byte, string, string, error) {
	switch format {
	case accountExportCSV:
		data, err := encodeAccountCSV(accounts)
		return data, "text/csv; charset=utf-8", "csv", err
	case accountExportXLSX:
		data, err := encodeAccountXLSX(accounts)
		return data, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "xlsx", err
	default:
		return nil, "", "", ErrInvalidRequest
	}
}

func accountExportRows(accounts []Account) [][]string {
	rows := make([][]string, 0, len(accounts)+1)
	rows = append(rows, []string{
		"Code", "Account", "Account type", "Normal balance", "Status", "System account",
	})
	for _, account := range accounts {
		status := "Inactive"
		if account.IsActive {
			status = "Active"
		}
		system := "No"
		if account.IsSystem {
			system = "Yes"
		}
		rows = append(rows, []string{
			account.Code, account.Name, account.Type, account.NormalBalance, status, system,
		})
	}
	return rows
}

func encodeAccountCSV(accounts []Account) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	for index, row := range accountExportRows(accounts) {
		if index > 0 {
			for cellIndex := range row {
				row[cellIndex] = safeSpreadsheetText(row[cellIndex])
			}
		}
		if err := writer.Write(row); err != nil {
			return nil, fmt.Errorf("write account CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("finish account CSV: %w", err)
	}
	return buffer.Bytes(), nil
}

func encodeAccountXLSX(accounts []Account) ([]byte, error) {
	file := excelize.NewFile()
	defer file.Close()

	const sheet = "Accounts"
	if err := file.SetSheetName(file.GetSheetName(0), sheet); err != nil {
		return nil, fmt.Errorf("name account export sheet: %w", err)
	}
	headerStyle, err := file.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"176B5B"}, Pattern: 1},
	})
	if err != nil {
		return nil, fmt.Errorf("style account export header: %w", err)
	}
	for rowIndex, row := range accountExportRows(accounts) {
		for columnIndex, value := range row {
			cell, err := excelize.CoordinatesToCellName(columnIndex+1, rowIndex+1)
			if err != nil {
				return nil, fmt.Errorf("locate account export cell: %w", err)
			}
			if err := file.SetCellStr(sheet, cell, value); err != nil {
				return nil, fmt.Errorf("write account export cell: %w", err)
			}
		}
	}
	if err := file.SetCellStyle(sheet, "A1", "F1", headerStyle); err != nil {
		return nil, fmt.Errorf("style account export header cells: %w", err)
	}
	for column, width := range map[string]float64{
		"A": 14, "B": 42, "C": 18, "D": 20, "E": 14, "F": 18,
	} {
		if err := file.SetColWidth(sheet, column, column, width); err != nil {
			return nil, fmt.Errorf("size account export column: %w", err)
		}
	}
	lastCell, err := excelize.CoordinatesToCellName(6, len(accounts)+1)
	if err != nil {
		return nil, fmt.Errorf("locate account export range: %w", err)
	}
	if err := file.AutoFilter(sheet, "A1:"+lastCell, nil); err != nil {
		return nil, fmt.Errorf("enable account export filters: %w", err)
	}
	if err := file.SetPanes(sheet, &excelize.Panes{
		Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
	}); err != nil {
		return nil, fmt.Errorf("freeze account export header: %w", err)
	}
	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("encode account Excel workbook: %w", err)
	}
	return buffer.Bytes(), nil
}

func safeSpreadsheetText(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}
