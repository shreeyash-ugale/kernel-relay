package run

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeStep struct {
	name string
	log  *[]string
	err  error
}

func (s fakeStep) Name() string { return s.name }
func (s fakeStep) Start(context.Context) error {
	*s.log = append(*s.log, "start:"+s.name)
	return s.err
}
func (s fakeStep) Stop(context.Context) error {
	*s.log = append(*s.log, "stop:"+s.name)
	return nil
}

func TestLifecycleStopsInReverseOrderOnFailure(t *testing.T) {
	var log []string
	l := New(fakeStep{"scheduler", &log, nil}, fakeStep{"xdp", &log, errors.New("unsupported")}, fakeStep{"traffic", &log, nil})
	if err := l.Start(context.Background()); err == nil {
		t.Fatal("expected start failure")
	}
	want := []string{"start:scheduler", "start:xdp", "stop:scheduler"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("got %v, want %v", log, want)
	}
}
