// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package excel

import (
	"path/filepath"
	"testing"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/renderers"
)

func TestWriteExcelReportReturnsErrorWhenFileCannotBeSaved(t *testing.T) {
	data := renderers.NewReportData(filepath.Join(t.TempDir(), "missing", "report"), true, models.NewStageConfigsWithDefaults())

	if err := WriteExcelReport(&data); err == nil {
		t.Fatal("expected an error when the output directory does not exist")
	}
}
