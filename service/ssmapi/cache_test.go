package ssmapi

import (
	"bytes"
	"slices"
	"testing"

	json "github.com/sagernet/sing/common/json"
)

func newCacheTestService(tag string) (*Service, *fakeManagedSSMServer, *UserManager) {
	traffic := NewTrafficManager()
	server := &fakeManagedSSMServer{}
	user := NewUserManager(server, traffic)
	return &Service{
		traffics: map[string]*TrafficManager{tag: traffic},
		users:    map[string]*UserManager{tag: user},
	}, server, user
}

func encodedCacheUserNames(t *testing.T, cacheBinary []byte, tag string) []string {
	t.Helper()
	cache, err := json.UnmarshalExtended[*Cache](cacheBinary)
	if err != nil {
		t.Fatalf("decode encoded cache: %v", err)
	}
	if cache.Endpoints == nil {
		t.Fatal("encoded cache has no endpoints")
	}
	endpoint, loaded := cache.Endpoints.Get(tag)
	if !loaded {
		t.Fatalf("encoded cache has no endpoint %q", tag)
	}
	if endpoint == nil {
		t.Fatalf("encoded cache endpoint %q is nil", tag)
	}
	if endpoint.Users == nil {
		return nil
	}
	entries := endpoint.Users.Entries()
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Key
	}
	return names
}

func TestCachePreservesUserOrderAcrossRoundTrip(t *testing.T) {
	const tag = "main"
	service, server, manager := newCacheTestService(tag)

	for _, user := range []struct {
		name     string
		password string
	}{
		{name: "zoe", password: "zoe-psk"},
		{name: "alice", password: "alice-psk"},
		{name: "mike", password: "mike-psk"},
	} {
		if err := manager.Add(user.name, user.password); err != nil {
			t.Fatalf("Add(%q): %v", user.name, err)
		}
	}
	if err := manager.Update("alice", "alice-rotated"); err != nil {
		t.Fatalf("Update existing user: %v", err)
	}
	if err := manager.Update("bob", "bob-psk"); err != nil {
		t.Fatalf("Update new user: %v", err)
	}
	if err := manager.Delete("mike"); err != nil {
		t.Fatalf("Delete user: %v", err)
	}

	wantNames := []string{"zoe", "alice", "bob"}
	wantPasswords := []string{"zoe-psk", "alice-rotated", "bob-psk"}
	if slices.IsSorted(wantNames) {
		t.Fatal("test fixture must use a non-sorted insertion order")
	}
	requireUsers(t, manager.List(), wantNames, wantPasswords)
	requireLastUpdate(t, server, wantNames, wantPasswords)

	firstCache, err := service.encodeCache()
	if err != nil {
		t.Fatalf("encodeCache: %v", err)
	}
	if got := encodedCacheUserNames(t, firstCache, tag); !slices.Equal(got, wantNames) {
		t.Fatalf("serialized user names = %v, want %v", got, wantNames)
	}

	reloaded, reloadedServer, reloadedManager := newCacheTestService(tag)
	if err := reloaded.decodeCache(firstCache); err != nil {
		t.Fatalf("decodeCache: %v", err)
	}
	requireUsers(t, reloadedManager.List(), wantNames, wantPasswords)
	requireLastUpdate(t, reloadedServer, wantNames, wantPasswords)
	for i := 0; i < 64; i++ {
		requireUsers(t, reloadedManager.List(), wantNames, wantPasswords)
	}

	secondCache, err := reloaded.encodeCache()
	if err != nil {
		t.Fatalf("encodeCache after reload: %v", err)
	}
	if !bytes.Equal(secondCache, firstCache) {
		t.Fatalf("cache changed across a reload/encode round trip:\nfirst:\n%s\nsecond:\n%s", firstCache, secondCache)
	}

	// Continue mutating the reloaded user list in a non-sorted order.
	if err := reloadedManager.Update("zoe", "zoe-rotated"); err != nil {
		t.Fatalf("Update existing user after reload: %v", err)
	}
	wantPasswords[0] = "zoe-rotated"
	if err := reloadedManager.Add("yara", "yara-psk"); err != nil {
		t.Fatalf("Add after reload: %v", err)
	}
	wantNames = append(wantNames, "yara")
	wantPasswords = append(wantPasswords, "yara-psk")
	if err := reloadedManager.Delete("alice"); err != nil {
		t.Fatalf("Delete after reload: %v", err)
	}
	index := slices.Index(wantNames, "alice")
	wantNames = slices.Delete(wantNames, index, index+1)
	wantPasswords = slices.Delete(wantPasswords, index, index+1)
	if err := reloadedManager.Update("quinn", "quinn-psk"); err != nil {
		t.Fatalf("Update new user after reload: %v", err)
	}
	wantNames = append(wantNames, "quinn")
	wantPasswords = append(wantPasswords, "quinn-psk")
	if slices.IsSorted(wantNames) {
		t.Fatal("test fixture must use a non-sorted order after reload")
	}
	requireUsers(t, reloadedManager.List(), wantNames, wantPasswords)
	requireLastUpdate(t, reloadedServer, wantNames, wantPasswords)

	thirdCache, err := reloaded.encodeCache()
	if err != nil {
		t.Fatalf("encodeCache after mutation: %v", err)
	}
	if got := encodedCacheUserNames(t, thirdCache, tag); !slices.Equal(got, wantNames) {
		t.Fatalf("serialized user names after mutation = %v, want %v", got, wantNames)
	}
	final, finalServer, finalManager := newCacheTestService(tag)
	if err := final.decodeCache(thirdCache); err != nil {
		t.Fatalf("decodeCache after mutation: %v", err)
	}
	requireUsers(t, finalManager.List(), wantNames, wantPasswords)
	requireLastUpdate(t, finalServer, wantNames, wantPasswords)
}

func TestCacheDecodeWithNilUsers(t *testing.T) {
	const tag = "main"
	service, server, manager := newCacheTestService(tag)

	cacheBinary := []byte(`{"endpoints":{"main":{"global_uplink":42,"users":null}}}`)
	if err := service.decodeCache(cacheBinary); err != nil {
		t.Fatalf("decodeCache: %v", err)
	}
	if users := manager.List(); len(users) != 0 {
		t.Fatalf("nil cached users produced %v", listUserNames(users))
	}
	requireLastUpdate(t, server, nil, nil)
	if uplink := service.traffics[tag].globalUplink.Load(); uplink != 42 {
		t.Fatalf("global uplink = %d, want 42", uplink)
	}

	encoded, err := service.encodeCache()
	if err != nil {
		t.Fatalf("encodeCache: %v", err)
	}
	if got := encodedCacheUserNames(t, encoded, tag); len(got) != 0 {
		t.Fatalf("serialized user names = %v, want empty", got)
	}

	reloaded, reloadedServer, reloadedManager := newCacheTestService(tag)
	if err := reloaded.decodeCache(encoded); err != nil {
		t.Fatalf("decodeCache of re-encoded cache: %v", err)
	}
	if users := reloadedManager.List(); len(users) != 0 {
		t.Fatalf("reloaded nil users produced %v", listUserNames(users))
	}
	requireLastUpdate(t, reloadedServer, nil, nil)
}
