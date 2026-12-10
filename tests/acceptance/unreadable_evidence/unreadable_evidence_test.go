// Package unreadableevidence verifies DIAG-TC-90: with one evidence source unreadable,
// the diagnostics page keeps the readable evidence in place, marks only the
// affected segment with the source and the reason it could not be read, tells a
// source failure apart from the object's own abnormality, and offers a
// download only after an export produced a bundle — a failed export states its
// reason and offers none. The page carries no modification entry, and a session
// without access does not see the target (DIAG-AC-45, DIAG-C-1, DIAG-C-2,
// KOSD-C-26, KOSD-C-59).
package unreadableevidence

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/tsic404/kosd/pkg/diagnostics"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/pages"
	"github.com/tsic404/kosd/pkg/write"

	product "github.com/tsic404/kos-diagnostics"
	"github.com/tsic404/kos-diagnostics/tests/acceptance/fixture"
)

func TestEvidenceRead__ReportsUnreadableSourcesAndExportState(t *testing.T) {
	world := fixture.Start(t)
	session := fixture.Session()
	ctx := context.Background()

	page, failure := world.NewShell(t).Service().Read(ctx, session, product.PageDiagnostics)
	if failure != nil {
		t.Fatalf("read the diagnostics page: %v", failure)
	}

	// The page offers no modification entry besides the export: the export is
	// its only action, and every other item states why it has none (DIAG-C-1).
	if len(page.Actions) != 1 || page.Actions[0].ID != product.ActionExport {
		t.Fatalf("page actions = %+v, want exactly the export action", page.Actions)
	}
	exportItem := itemOf(t, page, product.ItemExport)
	if exportItem.Entry == nil || exportItem.Entry.Method != http.MethodPost ||
		exportItem.Entry.Path != product.PathBundles {
		t.Fatalf("export entry = %+v, want POST %s", exportItem.Entry, product.PathBundles)
	}
	for _, item := range page.Items {
		if item.ID == product.ItemExport {
			continue
		}
		if item.Entry != nil {
			t.Fatalf("read-only item %q carries a modification entry", item.ID)
		}
		if !strings.Contains(item.Reason, "只读") {
			t.Fatalf("item %q reason = %q, want the stated read-only reason", item.ID, item.Reason)
		}
	}

	// The degraded object is visible with its reason, the object it points at
	// and the observation time of the value (DIAG-C-2).
	evidenceItem := itemOf(t, page, product.ItemEvidence)
	if evidenceItem.ObservedAt == nil || evidenceItem.ObservedAt.IsZero() {
		t.Fatal("the evidence item carries no observation time")
	}
	degradation, ok := itemOf(t, page, product.ItemDegradation).Value.(product.Degradation)
	if !ok {
		t.Fatalf("degradation item value = %T", itemOf(t, page, product.ItemDegradation).Value)
	}
	reason := reasonOf(t, degradation, "Application", fixture.Namespace, fixture.Application)
	if reason.Health != "Degraded" {
		t.Fatalf("degradation health = %q, want the application's degraded health", reason.Health)
	}
	if reason.Condition != string(diagnostics.LinkNode) || strings.TrimSpace(reason.Reason) == "" ||
		strings.TrimSpace(reason.NextAction) == "" {
		t.Fatalf("degradation reason = %+v, want the node segment, its reason and the next action", reason)
	}

	// Every segment is readable before the fault, and each names the object it
	// checked, the source it read and its conclusion (DIAG-C-2, KOSD-C-26).
	before := chainOf(t, evidenceOf(t, page), fixture.Application)
	for _, segment := range before.Segments {
		if !segment.Observable {
			t.Fatalf("segment %s is unobservable before the fault: %s", segment.Link, segment.Reason)
		}
		if len(segment.Evidence) == 0 {
			t.Fatalf("segment %s carries no evidence", segment.Link)
		}
		for _, entry := range segment.Evidence {
			if entry.Object.Kind == "" || strings.TrimSpace(entry.Source) == "" ||
				strings.TrimSpace(entry.Conclusion) == "" {
				t.Fatalf("segment %s evidence = %+v, want object, source and conclusion", segment.Link, entry)
			}
		}
	}
	node := segmentOf(t, before, isNode)
	if node.Evidence[0].ObservedAt != fixture.Now {
		t.Fatalf("the node evidence was observed at %v, want %v", node.Evidence[0].ObservedAt, fixture.Now)
	}
	if before.Conclusion.Object.Kind != "Node" || before.Conclusion.Object.Name != fixture.NodeName {
		t.Fatalf("chain conclusion = %+v, want the NotReady node", before.Conclusion)
	}
	widget := segmentOf(t, before, isWidget)
	if widget.Evidence[0].Source != fixture.AdapterSource {
		t.Fatalf("the extension evidence source = %q, want %q", widget.Evidence[0].Source, fixture.AdapterSource)
	}

	// A page read before any export carries no bundle document, so no download
	// can be offered while the export has not produced one (DIAG-C-2).
	pageJSON, err := json.Marshal(page)
	if err != nil {
		t.Fatalf("encode the page: %v", err)
	}
	for _, class := range []string{"conditionSnapshot", "recentEvents", "renderDiff", "versionMatrix"} {
		if strings.Contains(string(pageJSON), class) {
			t.Fatalf("the page read carries the bundle class %q before an export ran", class)
		}
	}

	// One evidence source becomes unreadable: the extension that provides the
	// diagnostic adapter is withdrawn (KOSD-C-28).
	world.DisableAdapter()
	pageAfter, failure := world.NewShell(t).Service().Read(ctx, session, product.PageDiagnostics)
	if failure != nil {
		t.Fatalf("read the diagnostics page after the fault: %v", failure)
	}
	after := chainOf(t, evidenceOf(t, pageAfter), fixture.Application)

	// The readable evidence stays in place: every kernel segment keeps its
	// link, object, evidence and conclusion, and none is dropped (DIAG-C-2).
	if beforeKernel, afterKernel := kernelSegments(before), kernelSegments(after); !reflect.DeepEqual(beforeKernel, afterKernel) {
		t.Fatalf("readable segments changed after the fault:\nbefore = %+v\nafter  = %+v", beforeKernel, afterKernel)
	}

	// The affected segment keeps its place and names the source it could not
	// read and the reason (DIAG-C-2, DIAG-AC-45).
	unreadable := segmentsWhere(after, func(segment diagnostics.Segment) bool { return !segment.Observable })
	if len(unreadable) != 1 {
		t.Fatalf("unobservable segments = %d, want exactly the affected one", len(unreadable))
	}
	faulty := unreadable[0]
	if faulty.Object.Group != fixture.WidgetGroup || faulty.Object.Kind != "Widget" ||
		faulty.Object.Namespace != fixture.Namespace || faulty.Object.Name != fixture.WidgetName {
		t.Fatalf("the affected segment names %s, want the extension source", faulty.Object)
	}
	if !strings.Contains(faulty.Reason, fixture.WidgetGroup) || !strings.Contains(faulty.Reason, "Widget") {
		t.Fatalf("the affected segment reason = %q, want the source it could not read", faulty.Reason)
	}
	if len(faulty.Evidence) != 0 {
		t.Fatalf("the unobservable segment carries %d evidence entries", len(faulty.Evidence))
	}

	// A source failure and the object's own abnormality are told apart: the
	// conclusion still points at the NotReady node, with a different
	// explanation than the unreadable segment (DIAG-C-2).
	if after.Conclusion.Segment != diagnostics.LinkNode || after.Conclusion.Object.Kind != "Node" ||
		after.Conclusion.Object.Name != fixture.NodeName {
		t.Fatalf("chain conclusion = %+v, want the NotReady node, not the unreadable source", after.Conclusion)
	}
	if !strings.Contains(after.Conclusion.Summary, "未就绪") {
		t.Fatalf("chain conclusion summary = %q, want the node's own abnormality", after.Conclusion.Summary)
	}
	if faulty.Reason == after.Conclusion.Summary {
		t.Fatalf("the unreadable source and the object abnormality share the explanation %q", faulty.Reason)
	}
	if faulty.Object.Kind == after.Conclusion.Object.Kind && faulty.Object.Name == after.Conclusion.Object.Name {
		t.Fatalf("the unreadable segment and the conclusion point at the same object %s", faulty.Object)
	}

	// The unreadable source reaches the client as data, not only as a reason:
	// the response marks it unobservable while the readable segments stay.
	evidenceJSON, err := json.Marshal(evidenceOf(t, pageAfter))
	if err != nil {
		t.Fatalf("encode the evidence item: %v", err)
	}
	if !strings.Contains(string(evidenceJSON), `"observable":false`) ||
		!strings.Contains(string(evidenceJSON), fixture.WidgetGroup) {
		t.Fatalf("the evidence item does not carry the unobservable source and its reason: %s", evidenceJSON)
	}

	// Exporting while one source is unreadable still produces a bundle: the
	// readable evidence and the unreadable segment ride in it, and the
	// successful response is a downloadable document (DIAG-C-2, DIAG-AC-45).
	beforeExport := world.Snapshot(t)
	status, headers, encoded := world.Export(t, exportItem.Entry.Method, exportItem.Entry.Path, map[string]any{
		"namespace": fixture.Namespace, "name": fixture.Application,
	})
	if status != http.StatusOK {
		t.Fatalf("export with one unreadable source = %d %s", status, encoded)
	}
	disposition := headers.Get("Content-Disposition")
	if !strings.Contains(disposition, "attachment") ||
		!strings.Contains(disposition, "diagnostic-bundle-"+fixture.Application+".json") {
		t.Fatalf("Content-Disposition = %q, want an attachment named for the application", disposition)
	}
	if afterExport := world.Snapshot(t); afterExport != beforeExport {
		t.Fatal("the export changed stored objects")
	}
	bundle := diagnostics.Bundle{}
	if err := json.Unmarshal(encoded, &bundle); err != nil {
		t.Fatalf("decode the diagnostic bundle: %v", err)
	}
	if len(bundle.ConditionSnapshot) == 0 || !bundle.RecentEvents.Available ||
		!bundle.RenderDiff.Available || len(bundle.Capabilities) == 0 ||
		len(bundle.VersionMatrix.KernelAPIVersions) == 0 || len(bundle.VersionMatrix.Nodes) == 0 {
		t.Fatalf("the bundle is missing a content class: %+v", bundle)
	}
	inBundle := segmentsWhere(bundle.Evidence, isWidget)
	if len(inBundle) != 1 || inBundle[0].Observable || inBundle[0].Reason != faulty.Reason {
		t.Fatalf("bundle extension segment = %+v, want the unobservable segment kept with its reason", inBundle)
	}
	if beforeBundle := kernelSegments(before); !reflect.DeepEqual(beforeBundle, kernelSegments(bundle.Evidence)) {
		t.Fatalf("the bundle dropped or changed readable evidence: %+v", kernelSegments(bundle.Evidence))
	}
	target := filepath.Join(t.TempDir(), "diagnostic-bundle.json")
	if err := os.WriteFile(target, encoded, 0o600); err != nil {
		t.Fatalf("write the diagnostic bundle: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil || info.Size() == 0 {
		t.Fatalf("the downloaded bundle is missing or empty: %v", err)
	}

	// A failed export states its reason and offers no download (DIAG-C-2,
	// DIAG-AC-45). The read of one segment fails after the page was rendered,
	// so the failure belongs to this export and not to the page state.
	client, ok := world.Dynamic.(*dynamicfake.FakeDynamicClient)
	if !ok {
		t.Fatalf("the world's client is %T, want the fake dynamic client", world.Dynamic)
	}
	failReads := true
	client.PrependReactor("get", "deployments", func(k8stesting.Action) (bool, runtime.Object, error) {
		if !failReads {
			return false, nil, nil
		}
		return true, nil, errors.New("simulated unreadable evidence source")
	})
	status, failureHeaders, failureBody := world.Export(t, exportItem.Entry.Method, exportItem.Entry.Path, map[string]any{
		"namespace": fixture.Namespace, "name": fixture.Application,
	})
	if status != http.StatusInternalServerError {
		t.Fatalf("failed export = %d %s, want the read failure", status, failureBody)
	}
	if disposition := failureHeaders.Get("Content-Disposition"); disposition != "" {
		t.Fatalf("the failed export offers a download: Content-Disposition = %q", disposition)
	}
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Stage   string `json:"stage"`
		} `json:"error"`
	}
	if err := json.Unmarshal(failureBody, &envelope); err != nil {
		t.Fatalf("decode the failed export answer: %v", err)
	}
	if envelope.Error.Code == "" || strings.TrimSpace(envelope.Error.Message) == "" || envelope.Error.Stage == "" {
		t.Fatalf("the failed export states no reason: %s", failureBody)
	}
	var failureDocument map[string]any
	if err := json.Unmarshal(failureBody, &failureDocument); err != nil {
		t.Fatalf("decode the failed export answer: %v", err)
	}
	for _, class := range []string{"application", "conditionSnapshot", "evidence"} {
		if _, found := failureDocument[class]; found {
			t.Fatalf("the failed export answered a bundle with %q", class)
		}
	}

	// The readable evidence survives the failed export, and a recovered source
	// exports again with a download (DIAG-C-2, DIAG-AC-45).
	failReads = false
	pageRecovered, failure := world.NewShell(t).Service().Read(ctx, session, product.PageDiagnostics)
	if failure != nil {
		t.Fatalf("read the page after the failed export: %v", failure)
	}
	recovered := chainOf(t, evidenceOf(t, pageRecovered), fixture.Application)
	if !reflect.DeepEqual(kernelSegments(after), kernelSegments(recovered)) {
		t.Fatalf("the failed export dropped readable evidence: %+v", kernelSegments(recovered))
	}
	recoveredUnreadable := segmentsWhere(recovered, func(segment diagnostics.Segment) bool { return !segment.Observable })
	if len(recoveredUnreadable) != 1 || recoveredUnreadable[0].Reason != faulty.Reason {
		t.Fatalf("recovered unreadable segment = %+v, want the same segment and reason", recoveredUnreadable)
	}
	status, headers, encoded = world.Export(t, exportItem.Entry.Method, exportItem.Entry.Path, map[string]any{
		"namespace": fixture.Namespace, "name": fixture.Application,
	})
	if status != http.StatusOK {
		t.Fatalf("export after recovery = %d %s", status, encoded)
	}
	if disposition := headers.Get("Content-Disposition"); !strings.Contains(disposition, "attachment") {
		t.Fatalf("Content-Disposition after recovery = %q, want an attachment", disposition)
	}
}

func TestEvidenceRead__HidesTargetsFromAnUnauthorizedSession(t *testing.T) {
	world := fixture.Start(t)
	ctx := context.Background()

	// The Owner sees the degraded target the journey starts from; the hidden
	// sessions are judged against that contrast (KOSD-C-59).
	ownerPage, failure := world.NewShell(t).Service().Read(ctx, fixture.Session(), product.PageDiagnostics)
	if failure != nil {
		t.Fatalf("read the diagnostics page as the Owner: %v", failure)
	}
	if !hasTarget(exportTargets(t, ownerPage), fixture.Namespace, fixture.Application) {
		t.Fatalf("the Owner's export targets = %+v, want the degraded application", exportTargets(t, ownerPage).Applications)
	}
	if !chainPresent(t, evidenceOf(t, ownerPage), fixture.Application) {
		t.Fatal("the Owner's evidence carries no chain for the degraded application")
	}

	// A session without access to the application reads the page without the
	// target: no evidence chain, no export target and no degradation reason
	// for it, and the read itself does not fail (DIAG-C-2, KOSD-C-59).
	for _, session := range []identity.Session{
		{Username: "bob", Role: write.RoleMember},
		{Username: "guest", Role: write.RoleGuest},
	} {
		page, failure := world.NewShell(t).Service().Read(ctx, session, product.PageDiagnostics)
		if failure != nil {
			t.Fatalf("%s read the diagnostics page: %v", session.Username, failure)
		}
		evidence := evidenceOf(t, page)
		if chainPresent(t, evidence, fixture.Application) {
			t.Fatalf("%s sees the %s evidence chain", session.Username, fixture.Application)
		}
		for _, application := range evidence.Applications {
			if application.Namespace == fixture.Namespace && application.Name == fixture.Application {
				t.Fatalf("%s sees the hidden application in the evidence item", session.Username)
			}
		}
		if hasTarget(exportTargets(t, page), fixture.Namespace, fixture.Application) {
			t.Fatalf("%s sees the hidden application in the export targets", session.Username)
		}
		degradation, ok := itemOf(t, page, product.ItemDegradation).Value.(product.Degradation)
		if !ok {
			t.Fatalf("%s degradation item value = %T", session.Username, itemOf(t, page, product.ItemDegradation).Value)
		}
		for _, reason := range degradation.Reasons {
			if reason.Namespace == fixture.Namespace && reason.Name == fixture.Application {
				t.Fatalf("%s sees the hidden application in the degradation reasons", session.Username)
			}
		}
	}
}

// chainPresent reports whether the evidence item carries a chain for one
// application.
func chainPresent(t *testing.T, evidence product.Evidence, name string) bool {
	t.Helper()
	for _, entry := range evidence.Applications {
		if entry.Name == name && entry.Chain != nil {
			return true
		}
	}
	return false
}

// exportTargets returns the export item's value.
func exportTargets(t *testing.T, page pages.Page) product.ExportTargets {
	t.Helper()
	targets, ok := itemOf(t, page, product.ItemExport).Value.(product.ExportTargets)
	if !ok {
		t.Fatalf("export item value = %T", itemOf(t, page, product.ItemExport).Value)
	}
	return targets
}

// hasTarget reports whether the export targets name one application.
func hasTarget(targets product.ExportTargets, namespace, name string) bool {
	for _, target := range targets.Applications {
		if target.Namespace == namespace && target.Name == name {
			return true
		}
	}
	return false
}

// itemOf returns one rendered item.
func itemOf(t *testing.T, page pages.Page, id string) pages.Item {
	t.Helper()
	for _, item := range page.Items {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("page carries no item %q", id)
	return pages.Item{}
}

// evidenceOf reads the evidence item's value.
func evidenceOf(t *testing.T, page pages.Page) product.Evidence {
	t.Helper()
	evidence, ok := itemOf(t, page, product.ItemEvidence).Value.(product.Evidence)
	if !ok {
		t.Fatalf("evidence item value = %T", itemOf(t, page, product.ItemEvidence).Value)
	}
	return evidence
}

// chainOf returns one application's evidence chain.
func chainOf(t *testing.T, evidence product.Evidence, name string) diagnostics.Chain {
	t.Helper()
	for _, entry := range evidence.Applications {
		if entry.Name != name {
			continue
		}
		if entry.Chain == nil {
			t.Fatalf("application %s carries no chain: %s", name, entry.Error)
		}
		return *entry.Chain
	}
	t.Fatalf("evidence carries no chain for %s", name)
	return diagnostics.Chain{}
}

// reasonOf returns one application's degradation reason.
func reasonOf(t *testing.T, degradation product.Degradation, kind, namespace, name string) product.ReasonView {
	t.Helper()
	for _, reason := range degradation.Reasons {
		if reason.Kind == kind && reason.Namespace == namespace && reason.Name == name {
			return reason
		}
	}
	t.Fatalf("degradation carries no reason for %s %s/%s", kind, namespace, name)
	return product.ReasonView{}
}

// segmentsWhere returns the segments a predicate selects, so a case can require
// a segment to stay in place instead of only checking the ones that remain.
func segmentsWhere(chain diagnostics.Chain, match func(segment diagnostics.Segment) bool) []diagnostics.Segment {
	segments := make([]diagnostics.Segment, 0, len(chain.Segments))
	for _, segment := range chain.Segments {
		if match(segment) {
			segments = append(segments, segment)
		}
	}
	return segments
}

// segmentOf returns the one segment a predicate selects.
func segmentOf(t *testing.T, chain diagnostics.Chain, match func(segment diagnostics.Segment) bool) diagnostics.Segment {
	t.Helper()
	for _, segment := range chain.Segments {
		if match(segment) {
			return segment
		}
	}
	t.Fatalf("no segment matched among %d segments", len(chain.Segments))
	return diagnostics.Segment{}
}

// kernelSegments returns the segments that observed kernel objects, in chain
// order. The extension object and the component it reports on are not kernel
// evidence: the component segment disappears with its adapter, while every
// kernel segment must stay in place (DIAG-C-2).
func kernelSegments(chain diagnostics.Chain) []diagnostics.Segment {
	kinds := map[string]bool{
		"Application": true, "Endpoint": true, "Ingress": true,
		"Service": true, "Deployment": true, "Node": true,
	}
	segments := make([]diagnostics.Segment, 0, len(chain.Segments))
	for _, segment := range chain.Segments {
		if kinds[segment.Object.Kind] {
			segments = append(segments, segment)
		}
	}
	return segments
}

// isWidget selects the extension object's segment.
func isWidget(segment diagnostics.Segment) bool {
	return segment.Object.Group == fixture.WidgetGroup && segment.Object.Kind == "Widget"
}

// isNode selects the node segment.
func isNode(segment diagnostics.Segment) bool {
	return segment.Link == diagnostics.LinkNode && segment.Object.Kind == "Node"
}
