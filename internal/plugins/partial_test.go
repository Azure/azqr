// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package plugins

import (
	"context"
	"reflect"
	"testing"
)

func TestReportPartial(t *testing.T) {
	ctx, collector := WithPartialCollector(context.Background())
	ReportPartial(ctx, "subscription %s failed", "sub1")
	ReportPartial(ctx, "second")

	want := []string{"subscription sub1 failed", "second"}
	if got := collector.Reasons(); !reflect.DeepEqual(got, want) {
		t.Errorf("Reasons() = %v, want %v", got, want)
	}

	// Without a collector the call must be a harmless no-op.
	ReportPartial(context.Background(), "ignored")
}
