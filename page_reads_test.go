package diagnostics_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/tsic404/kosd/pkg/extension"

	product "github.com/tsic404/kos-diagnostics"
	"github.com/tsic404/kos-diagnostics/tests/acceptance/fixture"
)

// TestReadOfEveryItem__ReturnsItsDeclaredValue drives each page item through
// the product's own reader over a fake cluster — no HTTP server, no control
// plane — so the aggregation rules are covered as unit tests and the result
// each item returns is asserted (DIAG-C-1, KOSD-C-53).
func TestReadOfEveryItem__ReturnsItsDeclaredValue(t *testing.T) {
	world := fixture.Start(t)
	reader := world.Product()
	ctx := context.Background()
	session := fixture.Session()

	degradation, failure := reader.Read(ctx, session, extension.PageItem{ID: product.ItemDegradation})
	if failure != nil {
		t.Fatalf("read degradation: %v", failure)
	}
	degraded, ok := degradation.Value.(product.Degradation)
	if !ok {
		t.Fatalf("degradation value = %T, want product.Degradation", degradation.Value)
	}
	if degraded.Rule == "" {
		t.Fatal("the degradation item carries no rule")
	}
	if !slices.ContainsFunc(degraded.Reasons, func(reason product.ReasonView) bool {
		return reason.Kind == "Application" && reason.Name == fixture.Application
	}) {
		t.Fatalf("degradation reasons = %+v, want the degraded application", degraded.Reasons)
	}

	blocked, failure := reader.Read(ctx, session, extension.PageItem{ID: product.ItemBlocked})
	if failure != nil {
		t.Fatalf("read blocked: %v", failure)
	}
	blockedView, ok := blocked.Value.(product.Blocked)
	if !ok {
		t.Fatalf("blocked value = %T, want product.Blocked", blocked.Value)
	}
	if !slices.ContainsFunc(blockedView.Objects, func(object product.BlockedObject) bool {
		return object.Kind == "Application" && object.Name == fixture.BlockedApplication
	}) {
		t.Fatalf("blocked objects = %+v, want the blocked application", blockedView.Objects)
	}

	evidence, failure := reader.Read(ctx, session, extension.PageItem{ID: product.ItemEvidence})
	if failure != nil {
		t.Fatalf("read evidence: %v", failure)
	}
	evidenceView, ok := evidence.Value.(product.Evidence)
	if !ok {
		t.Fatalf("evidence value = %T, want product.Evidence", evidence.Value)
	}
	// The evidence item is the degraded application with its chain segment by
	// segment; only counting entries would pass even if the target application
	// were dropped or its chain lost (KOSD-C-26).
	if !slices.ContainsFunc(evidenceView.Applications, func(entry product.ApplicationEvidence) bool {
		return entry.Namespace == fixture.Namespace && entry.Name == fixture.Application &&
			entry.Chain != nil && len(entry.Chain.Segments) > 0
	}) {
		t.Fatalf("evidence = %+v, want %s/%s with a non-empty chain", evidenceView.Applications, fixture.Namespace, fixture.Application)
	}

	export, failure := reader.Read(ctx, session, extension.PageItem{ID: product.ItemExport})
	if failure != nil {
		t.Fatalf("read export: %v", failure)
	}
	targets, ok := export.Value.(product.ExportTargets)
	if !ok {
		t.Fatalf("export value = %T, want product.ExportTargets", export.Value)
	}
	if strings.TrimSpace(targets.Rule) == "" {
		t.Fatal("the export item carries no rule")
	}
	// The export item names the applications this session can export a bundle
	// for; only counting them would pass even if one target were dropped
	// (KOSD-C-53, KOSD-C-59).
	for _, name := range []string{fixture.Application, fixture.BlockedApplication} {
		if !slices.ContainsFunc(targets.Applications, func(target product.ExportTarget) bool {
			return target.Namespace == fixture.Namespace && target.Name == name
		}) {
			t.Errorf("export targets = %+v, want %s/%s", targets.Applications, fixture.Namespace, name)
		}
	}
}

// TestReadOfTheDeclaredPage__ReturnsEveryDeclaredItemStamped pins that the page
// shell resolves all four items the declaration fixes, stamps each value with
// the shell's clock and drops none (DIAG-C-1, KOSD-C-13).
func TestReadOfTheDeclaredPage__ReturnsEveryDeclaredItemStamped(t *testing.T) {
	world := fixture.Start(t)
	shell := world.NewShell(t)
	session := fixture.Session()

	page, failure := shell.Service().Read(context.Background(), session, product.PageDiagnostics)
	if failure != nil {
		t.Fatalf("read the diagnostics page: %v", failure)
	}
	want := map[string]bool{
		product.ItemBlocked:     true,
		product.ItemDegradation: true,
		product.ItemEvidence:    true,
		product.ItemExport:      true,
	}
	if len(page.Items) != len(want) {
		t.Fatalf("page carries %d items, want the %d the declaration fixes", len(page.Items), len(want))
	}
	for _, item := range page.Items {
		if !want[item.ID] {
			t.Errorf("page item %q is not one of the declared items", item.ID)
		}
		delete(want, item.ID)
		if item.Value == nil {
			t.Errorf("page item %q carries no value", item.ID)
		}
		if item.ObservedAt == nil || !item.ObservedAt.Equal(world.Now) {
			t.Errorf("page item %q observed at %v, want the shell clock %v", item.ID, item.ObservedAt, world.Now)
		}
	}
	for id := range want {
		t.Errorf("declared item %q is missing from the page", id)
	}
}
