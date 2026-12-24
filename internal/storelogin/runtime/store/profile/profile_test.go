package profile

import (
	"context"
	"testing"
)

func TestLoaderCachesGeneratedProfile(t *testing.T) {
	calls := 0
	l := loader{gate: make(chan struct{}, 1), load: func(context.Context) (Data, error) {
		calls++
		return Data{
			Metadata: []byte(`{"Revision":"3","ProductVersion":"27.1","ProductBuildVersion":"26B1","ProductType":"Mac99,1","UUID":"framework","PluginUUID":"plugin","SharedCacheFunctions":{"1":"_malloc"},"SharedCacheSlots":{"2":"___stack_chk_guard"},"RuntimeEntries":{"Commerce":{"store-global-close":1,"store-global-init":2,"store-kbsync":3,"keybag-import":4,"adi-start":5,"adi-end":6,"adi-otp":7},"ADIDMain":1,"FairPlayDMain":1,"FairPlayKext":{"kext-start":1,"kext-setup":2,"kext-init":3,"kext-message":4},"FairPlayKextPageOffset":0},"Pages":[{"Address":4096,"Offset":0}]}`),
			Pages:    make([]byte, 4096), Plugin: []byte{1},
		}, nil
	}}
	profile, err := l.loadData(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.loadData(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(profile.Pages) != 4096 {
		t.Fatalf("calls=%d pages=%d", calls, len(profile.Pages))
	}
}

func TestEmbeddedProfile(t *testing.T) {
	data, err := decodeEmbedded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := validateData(data); err != nil {
		t.Fatal(err)
	}
	entries, err := RuntimeEntries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if entries.ADIDMain == 0 || entries.FairPlayDMain == 0 {
		t.Fatal("embedded Store profile has no runtime entries")
	}
}
