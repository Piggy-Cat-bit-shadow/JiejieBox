package ssmapi

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

type ssmTestUpdate struct {
	users []string
	uPSKs []string
}

// fakeManagedSSMServer implements the only ManagedSSMServer method used by
// UserManager. The embedded nil interface supplies the other methods.
type fakeManagedSSMServer struct {
	adapter.ManagedSSMServer
	access  sync.Mutex
	updates []ssmTestUpdate
}

func (s *fakeManagedSSMServer) UpdateUsers(users []string, uPSKs []string) error {
	s.access.Lock()
	defer s.access.Unlock()
	s.updates = append(s.updates, ssmTestUpdate{
		users: slices.Clone(users),
		uPSKs: slices.Clone(uPSKs),
	})
	return nil
}

func (s *fakeManagedSSMServer) updateCount() int {
	s.access.Lock()
	defer s.access.Unlock()
	return len(s.updates)
}

func (s *fakeManagedSSMServer) lastUpdate(t *testing.T) ssmTestUpdate {
	t.Helper()
	s.access.Lock()
	defer s.access.Unlock()
	if len(s.updates) == 0 {
		t.Fatal("UpdateUsers was not called")
	}
	last := s.updates[len(s.updates)-1]
	return ssmTestUpdate{
		users: slices.Clone(last.users),
		uPSKs: slices.Clone(last.uPSKs),
	}
}

func listUserNames(users []*UserObject) []string {
	names := make([]string, len(users))
	for i, user := range users {
		names[i] = user.UserName
	}
	return names
}

func listUserPasswords(users []*UserObject) []string {
	passwords := make([]string, len(users))
	for i, user := range users {
		passwords[i] = user.Password
	}
	return passwords
}

func requireUsers(t *testing.T, users []*UserObject, wantNames []string, wantPasswords []string) {
	t.Helper()
	gotNames := listUserNames(users)
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("user names = %v, want %v", gotNames, wantNames)
	}
	gotPasswords := listUserPasswords(users)
	if !slices.Equal(gotPasswords, wantPasswords) {
		t.Fatalf("user passwords = %v, want %v", gotPasswords, wantPasswords)
	}
}

func requireLastUpdate(t *testing.T, server *fakeManagedSSMServer, wantNames []string, wantPasswords []string) {
	t.Helper()
	update := server.lastUpdate(t)
	if !slices.Equal(update.users, wantNames) {
		t.Fatalf("UpdateUsers names = %v, want %v", update.users, wantNames)
	}
	if !slices.Equal(update.uPSKs, wantPasswords) {
		t.Fatalf("UpdateUsers uPSKs = %v, want %v", update.uPSKs, wantPasswords)
	}
}

func TestUserManagerPreservesUserOrder(t *testing.T) {
	server := &fakeManagedSSMServer{}
	manager := NewUserManager(server, NewTrafficManager())

	names := []string{"zoe", "alice", "mike", "dave", "carol"}
	passwords := []string{"zoe-psk", "alice-psk", "mike-psk", "dave-psk", "carol-psk"}
	for i, username := range names {
		if err := manager.Add(username, passwords[i]); err != nil {
			t.Fatalf("Add(%q): %v", username, err)
		}
		requireUsers(t, manager.List(), names[:i+1], passwords[:i+1])
		requireLastUpdate(t, server, names[:i+1], passwords[:i+1])
	}

	// List and UpdateUsers must stay stable instead of following Go's
	// per-iteration map order.
	for i := 0; i < 128; i++ {
		requireUsers(t, manager.List(), names, passwords)
	}

	// Updating an existing user only replaces its password.
	if err := manager.Update("alice", "alice-rotated"); err != nil {
		t.Fatalf("Update existing user: %v", err)
	}
	passwords[1] = "alice-rotated"
	requireUsers(t, manager.List(), names, passwords)
	requireLastUpdate(t, server, names, passwords)
	if password, loaded := manager.Get("alice"); !loaded || password != "alice-rotated" {
		t.Fatalf("Get(alice) = %q, %v, want %q, true", password, loaded, "alice-rotated")
	}

	// Updating a new user appends it.
	if err := manager.Update("olivia", "olivia-psk"); err != nil {
		t.Fatalf("Update new user: %v", err)
	}
	names = append(names, "olivia")
	passwords = append(passwords, "olivia-psk")
	requireUsers(t, manager.List(), names, passwords)
	requireLastUpdate(t, server, names, passwords)

	deleteUser := func(username string) {
		t.Helper()
		if err := manager.Delete(username); err != nil {
			t.Fatalf("Delete(%q): %v", username, err)
		}
		index := slices.Index(names, username)
		if index == -1 {
			t.Fatalf("test fixture lost user %q", username)
		}
		names = slices.Delete(names, index, index+1)
		passwords = slices.Delete(passwords, index, index+1)
		requireUsers(t, manager.List(), names, passwords)
		requireLastUpdate(t, server, names, passwords)
	}
	// Delete from the middle, the front, and the end.
	deleteUser("mike")
	deleteUser("zoe")
	deleteUser("olivia")

	// Re-adding a deleted user appends it instead of reviving its old slot.
	if err := manager.Add("mike", "mike-psk-2"); err != nil {
		t.Fatalf("re-add user: %v", err)
	}
	names = append(names, "mike")
	passwords = append(passwords, "mike-psk-2")
	requireUsers(t, manager.List(), names, passwords)
	requireLastUpdate(t, server, names, passwords)

	// A failed duplicate Add does not mutate the order or notify the server.
	updateCount := server.updateCount()
	if err := manager.Add("alice", "duplicate-psk"); err == nil {
		t.Fatal("Add of an existing user returned nil error")
	}
	if got := server.updateCount(); got != updateCount {
		t.Fatalf("failed duplicate Add called UpdateUsers: count = %d, want %d", got, updateCount)
	}
	requireUsers(t, manager.List(), names, passwords)
	requireLastUpdate(t, server, names, passwords)

	// Deleting an absent user leaves the existing order untouched.
	if err := manager.Delete("nobody"); err != nil {
		t.Fatalf("Delete absent user: %v", err)
	}
	requireUsers(t, manager.List(), names, passwords)
	requireLastUpdate(t, server, names, passwords)
}

func TestUserManagerListOrderStableAcrossRepeatedCalls(t *testing.T) {
	const userCount = 12
	names := make([]string, userCount)
	passwords := make([]string, userCount)
	// Reverse lexical order so a sorted fallback cannot accidentally pass.
	for i := range userCount {
		id := userCount - 1 - i
		names[i] = fmt.Sprintf("user-%02d", id)
		passwords[i] = fmt.Sprintf("psk-%02d", id)
	}

	server := &fakeManagedSSMServer{}
	manager := NewUserManager(server, NewTrafficManager())
	for i := range names {
		if err := manager.Add(names[i], passwords[i]); err != nil {
			t.Fatalf("Add(%q): %v", names[i], err)
		}
	}
	requireLastUpdate(t, server, names, passwords)
	for i := 0; i < 256; i++ {
		requireUsers(t, manager.List(), names, passwords)
	}
}
