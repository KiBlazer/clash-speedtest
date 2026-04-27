package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	if f.restoreErr && nodeName == "node-a" && len(f.selected) > 1 {
		return errors.New("restore failed")
	}
	f.group.Now = nodeName
	return nil
}

type fakeMeasurer struct {
	err     error
	cancel  context.CancelFunc
	blocked bool
}

func (f fakeMeasurer) Run(ctx context.Context, targets []measure.Target) ([]measure.TargetResult, error) {
	if f.cancel != nil {
		f.cancel()
	}
	if f.blocked {
		<-ctx.Done()
		return nil, ctx.Err()
	}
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

func TestGroupWithProgressReportsEachNodeBeforeTesting(t *testing.T) {
	client := &fakeClash{group: clash.Group{Name: "AI", Now: "node-a", Options: []string{"node-a", "node-b"}}}
	var progress []string
	_, _, err := GroupWithProgress(context.Background(), config.Default(), client, func(node string) Measurer {
		return fakeMeasurer{}
	}, "AI", 0, func(current, total int, node string) {
		progress = append(progress, fmt.Sprintf("%d/%d %s", current, total, node))
	})
	if err != nil {
		t.Fatalf("GroupWithProgress: %v", err)
	}
	want := []string{"1/2 node-a", "2/2 node-b"}
	if strings.Join(progress, "\n") != strings.Join(want, "\n") {
		t.Fatalf("progress = %#v, want %#v", progress, want)
	}
}

func TestGroupWithOptionsTestsOnlyProvidedNodes(t *testing.T) {
	client := &fakeClash{group: clash.Group{Name: "AI", Now: "node-a", Options: []string{"node-a", "新加坡-a", "日本-b"}}}
	results, _, err := GroupWithOptions(context.Background(), config.Default(), client, func(node string) Measurer {
		return fakeMeasurer{}
	}, "AI", []string{"新加坡-a"}, 0, nil)
	if err != nil {
		t.Fatalf("GroupWithOptions: %v", err)
	}
	if len(results) != 1 || results[0].NodeName != "新加坡-a" {
		t.Fatalf("results = %#v", results)
	}
	want := []string{"新加坡-a", "node-a"}
	if strings.Join(client.selected, "\n") != strings.Join(want, "\n") {
		t.Fatalf("selected = %#v, want %#v", client.selected, want)
	}
}

func TestGroupRestoresOriginalWhenContextIsCanceled(t *testing.T) {
	client := &fakeClash{group: clash.Group{Name: "AI", Now: "node-a", Options: []string{"node-a", "node-b"}}}
	ctx, cancel := context.WithCancel(context.Background())
	results, warnings, err := Group(ctx, config.Default(), client, func(node string) Measurer {
		if node == "node-b" {
			return fakeMeasurer{cancel: cancel}
		}
		return fakeMeasurer{}
	}, "AI", 0)
	if err == nil {
		t.Fatalf("expected cancellation error")
	}
	if len(results) != 2 {
		t.Fatalf("results = %#v", results)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v", warnings)
	}
	want := []string{"node-a", "node-b", "node-a"}
	if strings.Join(client.selected, "\n") != strings.Join(want, "\n") {
		t.Fatalf("selected = %#v, want %#v", client.selected, want)
	}
}

func TestFilterOptionsByKeyword(t *testing.T) {
	got := FilterOptions([]string{"🇸🇬6新加坡", "🇯🇵7日本", "Singapore 01"}, "新加坡")
	if len(got) != 1 || got[0] != "🇸🇬6新加坡" {
		t.Fatalf("got %#v", got)
	}
	got = FilterOptions([]string{"Singapore 01", "Japan 01"}, "sing")
	if len(got) != 1 || got[0] != "Singapore 01" {
		t.Fatalf("got %#v", got)
	}
	got = FilterOptions([]string{"🇸🇬6新加坡", "🇯🇵7日本", "🇺🇸11美国", "🇰🇷8韩国"}, "新加坡, 美国 日本")
	want := []string{"🇸🇬6新加坡", "🇯🇵7日本", "🇺🇸11美国"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
