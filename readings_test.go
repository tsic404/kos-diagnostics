package diagnostics

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tsic404/kosd/api"
	"github.com/tsic404/kosd/api/v1beta1"
	"github.com/tsic404/kosd/pkg/controlplane"
	diagnostic "github.com/tsic404/kosd/pkg/diagnostics"
	"github.com/tsic404/kosd/pkg/extension"
	"github.com/tsic404/kosd/pkg/identity"
	"github.com/tsic404/kosd/pkg/write"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

// session is the Owner session a unit case reads as (KOSD-C-59).
func session() identity.Session { return identity.Session{Username: "owner", Role: write.RoleOwner} }

// appListKinds is the smallest list the reader needs: the degradation, blocked,
// evidence and export items all list applications first (KOSD-C-53).
func appListKinds(t *testing.T) map[schema.GroupVersionResource]string {
	kinds := map[schema.GroupVersionResource]string{}
	resource, known := api.ResourceName("Application")
	if !known {
		t.Fatal("the kernel does not serve Application")
	}
	kinds[schema.GroupVersionResource{
		Group: api.Group, Version: v1beta1.GroupVersion.Version, Resource: resource,
	}] = "ApplicationList"
	return kinds
}

// TestNewReader__BindsTheInjectedClientEnvironmentAndClock checks that the
// reader a host registers binds the injected cluster client, extension state
// and read clock, and that a nil clock falls back to time.Now (DIAG-C-1).
func TestNewReader__BindsTheInjectedClientEnvironmentAndClock(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), appListKinds(t))
	environment := diagnostic.Environment{Adapters: []diagnostic.Adapter{{
		ID: "widget-diagnostics", Segment: diagnostic.LinkWorkload, Source: "widgets.example.test diagnostics",
	}}}
	reader := NewReader(client, environment, func() time.Time { return now })
	if reader == nil {
		t.Fatal("NewReader returned a nil reader")
	}
	if reader.Now == nil || reader.Now() != now {
		t.Fatalf("reader clock = %v, want %v", reader.Now(), now)
	}
	if reader.Dynamic != client {
		t.Fatalf("reader client = %p, want the injected client %p", reader.Dynamic, client)
	}
	if len(reader.Environment.Adapters) != 1 ||
		reader.Environment.Adapters[0].ID != "widget-diagnostics" {
		t.Fatalf("reader environment = %+v, want the injected adapters", reader.Environment)
	}

	withNilClock := NewReader(client, diagnostic.Environment{}, nil)
	got := withNilClock.clock()
	if delta := time.Since(got); got.IsZero() || delta < 0 || delta > time.Minute {
		t.Fatalf("nil clock read = %v, want time.Now", got)
	}
}

// TestReadOfUndeclaredItem__ReportsCapabilityMissing pins the response a page
// item this product never declared receives: a capability-missing failure
// naming the item, with no value and no side effects (DIAG-C-1).
func TestReadOfUndeclaredItem__ReportsCapabilityMissing(t *testing.T) {
	reader := NewReader(nil, diagnostic.Environment{}, nil)
	reading, failure := reader.Read(context.Background(), session(), extension.PageItem{ID: "no-such-item"})
	if failure == nil {
		t.Fatal("reading an undeclared item did not fail")
	}
	if failure.Code != controlplane.CodeCapabilityMissing ||
		failure.Stage != controlplane.StageCapability ||
		failure.SideEffects != controlplane.SideEffectsNone {
		t.Fatalf("failure = %+v, want capability_missing at the capability stage with no side effects", failure)
	}
	if !strings.Contains(failure.Message, "no-such-item") {
		t.Fatalf("failure message = %q, want the undeclared item named", failure.Message)
	}
	if reading.Value != nil || !reading.ObservedAt.IsZero() {
		t.Fatalf("failed read carries a value %+v at %v", reading.Value, reading.ObservedAt)
	}
	if got := unknownItem("no-such-item"); got.Code != controlplane.CodeCapabilityMissing {
		t.Fatalf("unknownItem code = %q, want %q", got.Code, controlplane.CodeCapabilityMissing)
	}
}

// failApplications makes every Application list read fail, so the degradation,
// evidence and export items report an unavailable cluster instead of an empty
// result (KOSD-C-53).
func failApplications(client *fake.FakeDynamicClient, stop *bool) {
	client.PrependReactor("list", "applications", func(k8stesting.Action) (bool, runtime.Object, error) {
		if *stop {
			return false, nil, nil
		}
		return true, nil, errors.New("simulated cluster read failure")
	})
}

// TestReadOfUnavailableCluster__ReportsReadFailureNotAnEmptyItem checks that a
// failed cluster read reaches the caller as a failure, never as a silently
// empty item (KOSD-C-53, DIAG-C-2).
func TestReadOfUnavailableCluster__ReportsReadFailureNotAnEmptyItem(t *testing.T) {
	stop := false
	client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), appListKinds(t))
	failApplications(client, &stop)
	reader := NewReader(client, diagnostic.Environment{}, nil)
	ctx := context.Background()

	for _, item := range []extension.PageItem{{ID: ItemDegradation}, {ID: ItemEvidence}, {ID: ItemExport}} {
		stop = false
		reading, failure := reader.Read(ctx, session(), item)
		if failure == nil {
			t.Fatalf("reading %s over a failed cluster returned %+v with no failure", item.ID, reading.Value)
		}
		if failure.Stage != controlplane.StageRead {
			t.Fatalf("reading %s failure stage = %q, want %q", item.ID, failure.Stage, controlplane.StageRead)
		}
		if reading.Value != nil {
			t.Fatalf("reading %s returned a value over a failed cluster", item.ID)
		}
	}
}

// TestExportTargetsOfEmptyCluster__ListsNoApplication checks that a cluster
// with no applications leaves the export item empty but readable, so the page
// still renders with no target rather than failing (DIAG-C-1).
func TestExportTargetsOfEmptyCluster__ListsNoApplication(t *testing.T) {
	reader := NewReader(
		fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), appListKinds(t)),
		diagnostic.Environment{}, nil,
	)
	reading, failure := reader.Read(context.Background(), session(), extension.PageItem{ID: ItemExport})
	if failure != nil {
		t.Fatalf("reading the export item over an empty cluster failed: %v", failure)
	}
	targets, ok := reading.Value.(ExportTargets)
	if !ok {
		t.Fatalf("export item value = %T, want ExportTargets", reading.Value)
	}
	if len(targets.Applications) != 0 {
		t.Fatalf("export targets = %+v, want none", targets.Applications)
	}
	if targets.Rule == "" {
		t.Fatal("the export item carries no rule")
	}
}
