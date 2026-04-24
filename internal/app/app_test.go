package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"clash-speedtest/internal/clash"
	"clash-speedtest/internal/config"
	"clash-speedtest/internal/measure"
)

type fakeClash struct {
	group      clash.Group
	selected   []string
	restoreErr bool
}

func (f *fakeClash) Groups(ctx context.Context) ([]clash.Group, error) {
	return []clash.Group{f.group}, nil
}

func (f *fakeClash) Group(ctx context.Context, name string) (clash.Group, error) {
	if name != f.group.Name {
		return clash.Group{}, errors.New("missing group")
	}
	return f.group, nil
}

func (f *fakeClash) Select(ctx context.Context, groupName, nodeName string) error {
	f.selected = append(f.selected, nodeName)
	if f.restoreErr && nodeName == f.group.Now {
		return errors.New("restore failed")
	}
	return nil
}

type fakeMeasurer struct {
	err error
}

func (f fakeMeasurer) Run(ctx context.Context, targets []measure.Target) ([]measure.TargetResult, error) {
	return []measure.TargetResult{{Name: "openai", Kind: "http", Success: f.err == nil, Duration: 10 * time.Millisecond, Error: errString(f.err)}}, f.err
}

func TestCurrentRunsMeasurement(t *testing.T) {
	results, err := Current(context.Background(), config.Default(), fakeMeasurer{})
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if len(results) != 1 || results[0].NodeName != "current" || results[0].Score <= 0 {
		t.Fatalf("results = %#v", results)
	}
}

func TestGroupTestsAllNodesAndRestoresOriginal(t *testing.T) {
	client := &fakeClash{group: clash.Group{Name: "AI", Now: "node-a", Options: []string{"node-a", "node-b"}}}
	results, warnings, err := Group(context.Background(), config.Default(), client, func(node string) Measurer {
		return fakeMeasurer{}
	}, "AI", 0)
	if err != nil {
		t.Fatalf("Group: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %#v", results)
	}
	want := []string{"node-a", "node-b", "node-a"}
	for i := range want {
		if client.selected[i] != want[i] {
			t.Fatalf("selected = %#v, want %#v", client.selected, want)
		}
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v", warnings)
	}
}

func TestGroupContinuesAfterMeasurementFailureAndWarnsOnRestore(t *testing.T) {
	client := &fakeClash{group: clash.Group{Name: "AI", Now: "node-a", Options: []string{"node-a", "node-b"}}, restoreErr: true}
	results, warnings, err := Group(context.Background(), config.Default(), client, func(node string) Measurer {
		if node == "node-b" {
			return fakeMeasurer{err: errors.New("timeout")}
		}
		return fakeMeasurer{}
	}, "AI", 0)
	if err != nil {
		t.Fatalf("Group: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %#v", results)
	}
	foundFailure := false
	for _, result := range results {
		foundFailure = foundFailure || len(result.Failures) > 0
	}
	if !foundFailure {
		t.Fatalf("expected failed node result: %#v", results)
	}
	if len(warnings) == 0 {
		t.Fatalf("expected restore warning")
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
