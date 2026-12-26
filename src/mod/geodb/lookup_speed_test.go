package geodb

import (
	"net"
	"testing"
	"time"
)

// Every lookup of an unknown address used to walk the whole dataset when the
// low memory mode was on, 10 to 40ms each. Any visitor could cause that
func TestLookupDoesNotScanDataset(t *testing.T) {
	store, err := NewGeoDb(nil, &StoreOptions{ExternalGeoDBFolder: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	const lookups = 2000
	start := time.Now()
	for i := range lookups {
		//Distinct addresses, so a cache of results cannot help
		store.search(net.IPv4(byte(1+i%220), byte(i/220), 7, 9).String())
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("%d lookups took %v", lookups, elapsed)
	}

	dataset := store.dataset.Load()
	if dataset.ipv4EntryCount == 0 || dataset.ipv6EntryCount == 0 {
		t.Fatal("the entry counts shown in the update status are missing")
	}
}
