package reference

import "testing"

func TestLookupSyscallKnown(t *testing.T) {
	s, ok := LookupSyscall("openat")
	if !ok {
		t.Fatal("expected openat to be known")
	}
	if s.Name != "openat" || s.Description == "" {
		t.Fatalf("unexpected syscall data: %+v", s)
	}
}

func TestLookupSyscallAlias(t *testing.T) {
	s, ok := LookupSyscall("open")
	if !ok {
		t.Fatal("expected alias 'open' to resolve")
	}
	if s.Name != "openat" {
		t.Fatalf("expected alias open -> openat, got %q", s.Name)
	}
}

func TestLookupSyscallCaseInsensitive(t *testing.T) {
	if _, ok := LookupSyscall("READ"); !ok {
		t.Fatal("expected case-insensitive lookup to succeed")
	}
}

func TestLookupSyscallUnknown(t *testing.T) {
	if _, ok := LookupSyscall("definitely_not_a_syscall"); ok {
		t.Fatal("expected unknown syscall to return ok=false")
	}
}

func TestLookupErrnoKnown(t *testing.T) {
	e, ok := LookupErrno("ENOENT")
	if !ok {
		t.Fatal("expected ENOENT to be known")
	}
	if e.Code != "ENOENT" || e.Description == "" {
		t.Fatalf("unexpected errno data: %+v", e)
	}
}

func TestLookupErrnoCaseInsensitive(t *testing.T) {
	e, ok := LookupErrno("econnrefused")
	if !ok {
		t.Fatal("expected lowercase errno to resolve")
	}
	if e.Code != "ECONNREFUSED" {
		t.Fatalf("expected normalized code, got %q", e.Code)
	}
}

func TestLookupErrnoUnknown(t *testing.T) {
	if _, ok := LookupErrno("ENOTANERRNO"); ok {
		t.Fatal("expected unknown errno to return ok=false")
	}
}
