package runtime

import (
	"sync"
	"testing"
)

func TestRuntime_CurrentReturnsInitial(t *testing.T) {
	t.Parallel()

	rev := &Revision{}
	rt := New(rev)

	if got := rt.Current(); got != rev {
		t.Fatalf("Current() = %p, want %p", got, rev)
	}
}

func TestRuntime_ApplySwapsAtomically_ReturnsOld(t *testing.T) {
	t.Parallel()

	oldRev := &Revision{}
	newRev := &Revision{}
	rt := New(oldRev)

	if got := rt.Apply(newRev); got != oldRev {
		t.Fatalf("Apply() old = %p, want %p", got, oldRev)
	}
	if got := rt.Current(); got != newRev {
		t.Fatalf("Current() = %p, want %p", got, newRev)
	}
}

func TestRuntime_ConcurrentReadDuringSwap(t *testing.T) {
	rt := New(&Revision{})
	revs := make([]*Revision, 20)
	for i := range revs {
		revs[i] = &Revision{}
	}

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				if rt.Current() == nil {
					t.Error("Current() = nil")
					return
				}
			}
		}()
	}
	for _, rev := range revs {
		rt.Apply(rev)
	}
	wg.Wait()

	if got := rt.Current(); got != revs[len(revs)-1] {
		t.Fatalf("Current() = %p, want final %p", got, revs[len(revs)-1])
	}
}
