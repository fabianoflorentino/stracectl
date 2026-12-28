// Package reference holds human-readable reference data for syscalls and
// errno values used by the `explain` and `triage` commands.
package reference

import "strings"

// Syscall describes a syscall for operators: what it does, why it fails and
// how to react.
type Syscall struct {
	Name        string
	Description string
	Signature   string
	Causes      []string
	Impact      string
	Remediation string
}

// Errno describes an errno value for operators.
type Errno struct {
	Code        string
	Description string
	Causes      []string
	Remediation string
}

// syscallAliases maps variant/legacy names to a canonical key.
var syscallAliases = map[string]string{
	"open":        "openat",
	"stat":        "fstat",
	"lstat":       "fstat",
	"newfstatat":  "fstat",
	"statx":       "fstat",
	"getdents":    "getdents64",
	"faccessat":   "access",
	"faccessat2":  "access",
	"accept":      "accept4",
	"recv":        "recvfrom",
	"recvmsg":     "recvfrom",
	"recvmmsg":    "recvfrom",
	"send":        "sendto",
	"sendmsg":     "sendto",
	"sendmmsg":    "sendto",
	"epoll_pwait": "epoll_wait",
	"ppoll":       "poll",
	"clone3":      "clone",
	"execveat":    "execve",
	"exit":        "exit_group",
	"waitpid":     "wait4",
	"waitid":      "wait4",
	"mmap2":       "mmap",
	"pipe2":       "pipe",
	"dup2":        "dup",
	"dup3":        "dup",
	"geteuid":     "getuid",
	"getegid":     "getuid",
}

var syscalls = map[string]Syscall{
	"read": {
		Name:        "read",
		Description: "Read bytes from a file descriptor into a buffer.",
		Signature:   "read(fd, buf, count) -> bytes_read",
		Causes:      []string{"EAGAIN: non-blocking fd with no data ready (expected in event loops)", "EBADF: fd is closed or not open for reading", "EINTR: interrupted by a signal"},
		Impact:      "High read counts indicate heavy data transfer; slow reads often point to storage or network latency.",
		Remediation: "Investigate slow reads on sockets for network latency; on files, check storage I/O.",
	},
	"write": {
		Name:        "write",
		Description: "Write bytes from a buffer to a file descriptor.",
		Signature:   "write(fd, buf, count) -> bytes_written",
		Causes:      []string{"EPIPE: peer closed the connection (SIGPIPE)", "EAGAIN: non-blocking fd with a full buffer", "ENOSPC: filesystem out of space"},
		Impact:      "Short writes and EPIPE indicate a peer disconnecting; ENOSPC indicates a full disk.",
		Remediation: "For EPIPE, handle or ignore SIGPIPE. For ENOSPC, free disk space or add capacity.",
	},
	"openat": {
		Name:        "openat",
		Description: "Open or create a file, returning a file descriptor.",
		Signature:   "openat(dirfd, pathname, flags, mode) -> fd",
		Causes:      []string{"ENOENT: path does not exist (normal during library loading)", "EACCES: permission denied", "EMFILE/ENFILE: process or system fd limit reached"},
		Impact:      "Persistent ENOENT on a critical path may indicate a missing config or binary; EMFILE indicates a leak or too-small limit.",
		Remediation: "Correlate ENOENT with the path; raise RLIMIT_NOFILE or fix fd leaks for EMFILE.",
	},
	"close": {
		Name:        "close",
		Description: "Close a file descriptor, releasing the kernel resource.",
		Signature:   "close(fd) -> 0",
		Causes:      []string{"EBADF: fd not open", "EIO: deferred write-back failed (data may be lost)"},
		Impact:      "EIO on close means data was not written to disk.",
		Remediation: "Never ignore EIO on close; treat it as a data-loss signal.",
	},
	"connect": {
		Name:        "connect",
		Description: "Initiate a connection on a socket.",
		Signature:   "connect(sockfd, addr, addrlen) -> 0",
		Causes:      []string{"ECONNREFUSED: nothing listening on the target", "ETIMEDOUT: no response (firewall, routing)", "ENETUNREACH/EHOSTUNREACH: network unreachable", "EINPROGRESS: non-blocking connect in progress (expected)"},
		Impact:      "Connect failures are the primary symptom of dependency outages.",
		Remediation: "Check the target service, DNS resolution and network policy. Happy Eyeballs makes one IPv4/IPv6 attempt fail spuriously.",
	},
	"accept4": {
		Name:        "accept4",
		Description: "Accept a new incoming connection on a listening socket.",
		Signature:   "accept4(sockfd, addr, addrlen, flags) -> fd",
		Causes:      []string{"EAGAIN: no pending connections (non-blocking)", "EMFILE: fd limit reached"},
		Impact:      "EMFILE here means the server cannot accept new clients.",
		Remediation: "Raise RLIMIT_NOFILE and check for fd leaks.",
	},
	"recvfrom": {
		Name:        "recvfrom",
		Description: "Receive data from a socket.",
		Signature:   "recvfrom(sockfd, buf, len, flags, src_addr, addrlen) -> bytes",
		Causes:      []string{"EAGAIN/EWOULDBLOCK: non-blocking, no data (expected)", "ECONNRESET: peer reset the connection"},
		Impact:      "ECONNRESET is common with keep-alive connections that were dropped.",
		Remediation: "EAGAIN is not an error; retry. Frequent ECONNRESET suggests an unstable peer.",
	},
	"sendto": {
		Name:        "sendto",
		Description: "Send data through a socket.",
		Signature:   "sendto(sockfd, buf, len, flags, dest_addr, addrlen) -> bytes",
		Causes:      []string{"EPIPE: peer closed (SIGPIPE)", "ECONNRESET: peer reset", "EAGAIN: buffer full"},
		Impact:      "EPIPE/ECONNRESET mean the peer is gone.",
		Remediation: "Handle SIGPIPE and reconnect logic; tune send buffers for EAGAIN.",
	},
	"futex": {
		Name:        "futex",
		Description: "Fast user-space locking primitive backing mutexes and condition variables.",
		Signature:   "futex(uaddr, op, val, timeout, uaddr2, val3) -> value",
		Causes:      []string{"EAGAIN: value mismatch (expected, retried)", "ETIMEDOUT: timed wait elapsed", "EINTR: interrupted"},
		Impact:      "High futex syscall counts indicate lock contention.",
		Remediation: "Reduce contention with finer-grained locking or lock-free structures.",
	},
	"epoll_wait": {
		Name:        "epoll_wait",
		Description: "Wait for events on an epoll file descriptor.",
		Signature:   "epoll_wait(epfd, events, maxevents, timeout) -> n_events",
		Causes:      []string{"EINTR: signal interrupted the wait"},
		Impact:      "The main blocking call in event-driven servers; latency here drives request latency.",
		Remediation: "High epoll_wait latency usually reflects slow handler work, not epoll itself.",
	},
	"clone": {
		Name:        "clone",
		Description: "Create a new process or thread.",
		Signature:   "clone(flags, stack, ptid, ctid, regs) -> child_pid",
		Causes:      []string{"EAGAIN: PID or memory limit reached", "ENOMEM: insufficient memory"},
		Impact:      "EAGAIN indicates process/thread limits (RLIMIT_NPROC, cgroup pids limit).",
		Remediation: "Raise the pids cgroup limit or RLIMIT_NPROC, or reduce thread churn.",
	},
	"execve": {
		Name:        "execve",
		Description: "Replace the current process image with a new program.",
		Signature:   "execve(pathname, argv, envp) -> (no return on success)",
		Causes:      []string{"ENOENT: executable not found", "EACCES: not executable", "ENOEXEC: invalid format"},
		Impact:      "Failed execve during startup is a common cause of CrashLoopBackOff.",
		Remediation: "Verify the binary path and execute permission; capture-on-exit helps here.",
	},
	"mmap": {
		Name:        "mmap",
		Description: "Map files or devices into memory, or allocate anonymous memory.",
		Signature:   "mmap(addr, length, prot, flags, fd, offset) -> addr",
		Causes:      []string{"ENOMEM: out of address space or memory", "EACCES: permission on the file"},
		Impact:      "ENOMEM on mmap indicates memory pressure.",
		Remediation: "Check RSS, cgroup memory limits and OOM events.",
	},
	"fsync": {
		Name:        "fsync",
		Description: "Flush file data and metadata to disk.",
		Signature:   "fsync(fd) -> 0",
		Causes:      []string{"EIO: storage error", "ENOSPC: no space left"},
		Impact:      "Slow fsync drives write-path latency for databases.",
		Remediation: "Investigate storage latency and durability settings.",
	},
	"ioctl": {
		Name:        "ioctl",
		Description: "Device-specific control operations on a file descriptor.",
		Signature:   "ioctl(fd, request, argp) -> value",
		Causes:      []string{"ENOTTY: not a terminal (common under pipes/containers)", "EINVAL/ENODEV: unsupported request"},
		Impact:      "ENOTTY is usually harmless.",
		Remediation: "Ignore ENOTTY unless it breaks a feature (e.g. interactive prompts).",
	},
	"poll": {
		Name:        "poll",
		Description: "Wait for events on a set of file descriptors.",
		Signature:   "poll(fds, nfds, timeout) -> n_ready",
		Causes:      []string{"EINTR: interrupted", "EINVAL: nfds too large"},
		Impact:      "Scales poorly with many fds; epoll is preferred.",
		Remediation: "Prefer epoll over poll for high fd counts.",
	},
	"socket": {
		Name:        "socket",
		Description: "Create a communication endpoint (socket).",
		Signature:   "socket(domain, type, protocol) -> fd",
		Causes:      []string{"EMFILE/ENFILE: fd limit", "EPROTONOSUPPORT: unsupported protocol"},
		Impact:      "EMFILE indicates fd exhaustion.",
		Remediation: "Raise limits or find the leak.",
	},
	"bind": {
		Name:        "bind",
		Description: "Assign a local address to a socket.",
		Signature:   "bind(sockfd, addr, addrlen) -> 0",
		Causes:      []string{"EADDRINUSE: port already in use", "EACCES: port < 1024 without CAP_NET_BIND_SERVICE"},
		Impact:      "EADDRINUSE means another process holds the port.",
		Remediation: "Check `ss -ltnp`; use a different port or SO_REUSEADDR.",
	},
	"listen": {
		Name:        "listen",
		Description: "Mark a socket as passive (ready to accept connections).",
		Signature:   "listen(sockfd, backlog) -> 0",
		Causes:      []string{"EADDRINUSE: address already bound"},
		Impact:      "Usually pairs with bind failures.",
		Remediation: "See bind.",
	},
	"getdents64": {
		Name:        "getdents64",
		Description: "Read directory entries from an open directory fd.",
		Signature:   "getdents64(fd, dirp, count) -> bytes_read",
		Causes:      []string{"EBADF/ENOTDIR: fd is not a directory"},
		Impact:      "High counts indicate directory scanning.",
		Remediation: "Directory scanning can be reduced with caching or inotify.",
	},
	"fstat": {
		Name:        "fstat",
		Description: "Retrieve file metadata (size, permissions, timestamps, inode).",
		Signature:   "fstat(fd, statbuf) -> 0",
		Causes:      []string{"ENOENT: path not found", "EACCES", "EBADF"},
		Impact:      "High fstat/stat rates are normal for web servers polling files.",
		Remediation: "Consider caching metadata where practical.",
	},
	"access": {
		Name:        "access",
		Description: "Check whether the calling process can access a file.",
		Signature:   "access(pathname, mode) -> 0",
		Causes:      []string{"ENOENT: file not found (usually harmless probing)", "EACCES: permission denied"},
		Impact:      "High ENOENT is expected for optional config probing.",
		Remediation: "Only investigate EACCES on files the app must access.",
	},
	"unlink": {
		Name:        "unlink",
		Description: "Delete a file (or unlinkat for relative paths).",
		Signature:   "unlink(pathname) -> 0",
		Causes:      []string{"ENOENT: already gone", "EACCES: permission", "EBUSY: in use"},
		Impact:      "Errors here can block cleanup or rotation.",
		Remediation: "Check permissions and parent directory ownership.",
	},
	"rename": {
		Name:        "rename",
		Description: "Rename or move a file.",
		Signature:   "rename(oldpath, newpath) -> 0",
		Causes:      []string{"ENOENT: source missing", "EXDEV: across filesystems", "EACCES"},
		Impact:      "EXDEV means the operation spans filesystems (atomic rename impossible).",
		Remediation: "Handle EXDEV with a copy+delete fallback.",
	},
	"nanosleep": {
		Name:        "nanosleep",
		Description: "Suspend the calling thread for a duration.",
		Signature:   "nanosleep(req, rem) -> 0",
		Causes:      []string{"EINTR: interrupted early"},
		Impact:      "High nanosleep counts may indicate busy-wait loops.",
		Remediation: "Investigate excessive sleeping patterns.",
	},
	"wait4": {
		Name:        "wait4",
		Description: "Wait for a child process to change state.",
		Signature:   "wait4(pid, status, options, rusage) -> child_pid",
		Causes:      []string{"ECHILD: no children", "EINTR"},
		Impact:      "Repeated ECHILD suggests missing reaping logic.",
		Remediation: "Ensure children are reaped to avoid zombies.",
	},
	"exit_group": {
		Name:        "exit_group",
		Description: "Terminate all threads in the thread group.",
		Signature:   "exit_group(status) -> (no return)",
		Causes:      []string{"(none)"},
		Impact:      "Exit status reflects application shutdown.",
		Remediation: "Correlate exit code with OOMKilled or crashes.",
	},
}

var errnos = map[string]Errno{
	"ENOENT": {
		Code:        "ENOENT",
		Description: "No such file or directory.",
		Causes:      []string{"Path does not exist", "Dynamic linker probing for shared libraries", "Optional config file that was never created"},
		Remediation: "Verify the path; ignore when it results from linker/config probing.",
	},
	"EACCES": {
		Code:        "EACCES",
		Description: "Permission denied.",
		Causes:      []string{"Insufficient file permissions", "SELinux/AppArmor policy", "Port < 1024 without capability", "Read-only filesystem"},
		Remediation: "Check permissions, filesystem mount flags and security policies.",
	},
	"EPERM": {
		Code:        "EPERM",
		Description: "Operation not permitted.",
		Causes:      []string{"Missing capability", "Seccomp filter blocks the syscall", "Privileged operation in a restricted container"},
		Remediation: "Check container securityContext and seccomp/AppArmor profiles.",
	},
	"EAGAIN": {
		Code:        "EAGAIN",
		Description: "Resource temporarily unavailable (retry).",
		Causes:      []string{"Non-blocking I/O with no data ready", "Process/thread limit reached (clone/fork)", "Transient resource exhaustion"},
		Remediation: "Usually not an error — retry or poll again.",
	},
	"ECONNREFUSED": {
		Code:        "ECONNREFUSED",
		Description: "Connection refused.",
		Causes:      []string{"No service listening on the target port", "Firewall or iptables REJECT", "Happy Eyeballs IPv4/IPv6 loser"},
		Remediation: "Check the target service is up and the port is listening.",
	},
	"ETIMEDOUT": {
		Code:        "ETIMEDOUT",
		Description: "Connection timed out.",
		Causes:      []string{"No response from peer", "Firewall dropping packets", "Routing or DNS issues"},
		Remediation: "Check network reachability, DNS and firewall rules.",
	},
	"ECONNRESET": {
		Code:        "ECONNRESET",
		Description: "Connection reset by peer.",
		Causes:      []string{"Peer closed abruptly", "Keep-alive connection dropped by an intermediary"},
		Remediation: "Reconnect logic; common on idle keep-alive connections.",
	},
	"EPIPE": {
		Code:        "EPIPE",
		Description: "Broken pipe.",
		Causes:      []string{"Writing to a closed socket or pipe", "SIGPIPE terminates the process by default"},
		Remediation: "Ignore or handle SIGPIPE; check peer lifecycle.",
	},
	"ENOMEM": {
		Code:        "ENOMEM",
		Description: "Cannot allocate memory.",
		Causes:      []string{"Memory limit reached (cgroup/RLIMIT_AS)", "System under memory pressure", "Address space exhaustion"},
		Remediation: "Check memory limits and OOM events; tune or add capacity.",
	},
	"EMFILE": {
		Code:        "EMFILE",
		Description: "Too many open files (process limit).",
		Causes:      []string{"RLIMIT_NOFILE too low", "File descriptor leak"},
		Remediation: "Raise RLIMIT_NOFILE; find and fix the fd leak.",
	},
	"ENFILE": {
		Code:        "ENFILE",
		Description: "Too many open files (system-wide limit).",
		Causes:      []string{"Kernel file-max reached"},
		Remediation: "Increase fs.file-max or reduce open fds across the system.",
	},
	"EBADF": {
		Code:        "EBADF",
		Description: "Bad file descriptor.",
		Causes:      []string{"fd is closed", "fd used in the wrong context", "Use-after-close bug"},
		Remediation: "Review fd lifecycle for double-close or use-after-close.",
	},
	"EINTR": {
		Code:        "EINTR",
		Description: "Interrupted system call.",
		Causes:      []string{"Signal delivered during a blocking call"},
		Remediation: "Expected; callers should retry or use SA_RESTART.",
	},
	"EADDRINUSE": {
		Code:        "EADDRINUSE",
		Description: "Address already in use.",
		Causes:      []string{"Another process bound the port", "TIME_WAIT without SO_REUSEADDR"},
		Remediation: "Find the holder with `ss -ltnp`; use SO_REUSEADDR.",
	},
	"EINVAL": {
		Code:        "EINVAL",
		Description: "Invalid argument.",
		Causes:      []string{"Bad syscall argument", "Unsupported flag combination"},
		Remediation: "Review the arguments and syscall semantics.",
	},
	"ENOSPC": {
		Code:        "ENOSPC",
		Description: "No space left on device.",
		Causes:      []string{"Disk full", "Inode exhaustion", "Disk quota reached"},
		Remediation: "Free space, clean inodes, or expand the volume.",
	},
	"EROFS": {
		Code:        "EROFS",
		Description: "Read-only file system.",
		Causes:      []string{"Write to a read-only mount", "Read-only rootfs in a container"},
		Remediation: "Write to a writable volume; mount read-write if intended.",
	},
	"ETXTBSY": {
		Code:        "ETXTBSY",
		Description: "Text file busy.",
		Causes:      []string{"Writing to an executable that is running"},
		Remediation: "Avoid overwriting running binaries (use atomic replace).",
	},
	"ESRCH": {
		Code:        "ESRCH",
		Description: "No such process.",
		Causes:      []string{"PID does not exist or has exited"},
		Remediation: "The target process is gone; expected during races.",
	},
	"ENOTTY": {
		Code:        "ENOTTY",
		Description: "Inappropriate ioctl for device.",
		Causes:      []string{"ioctl on a non-terminal fd (pipes, containers)"},
		Remediation: "Usually harmless; ignore unless a feature breaks.",
	},
	"EEXIST": {
		Code:        "EEXIST",
		Description: "File exists.",
		Causes:      []string{"O_CREAT|O_EXCL on an existing file", "mkdir of an existing directory"},
		Remediation: "Expected in create-exclusive patterns; handle or ignore.",
	},
	"EISDIR": {
		Code:        "EISDIR",
		Description: "Is a directory.",
		Causes:      []string{"Opening a directory for writing"},
		Remediation: "Check the path type before opening.",
	},
	"ENOTDIR": {
		Code:        "ENOTDIR",
		Description: "Not a directory.",
		Causes:      []string{"Path component is a file, not a directory"},
		Remediation: "Verify the path.",
	},
	"ENOTEMPTY": {
		Code:        "ENOTEMPTY",
		Description: "Directory not empty.",
		Causes:      []string{"rmdir on a non-empty directory"},
		Remediation: "Remove contents first, or use recursive deletion.",
	},
	"ENOSYS": {
		Code:        "ENOSYS",
		Description: "Function not implemented.",
		Causes:      []string{"Syscall blocked by seccomp", "Older kernel"},
		Remediation: "Check seccomp profiles and kernel version.",
	},
	"ENAMETOOLONG": {
		Code:        "ENAMETOOLONG",
		Description: "File name too long.",
		Causes:      []string{"Path exceeds PATH_MAX"},
		Remediation: "Shorten the path or use openat with relative components.",
	},
	"ELOOP": {
		Code:        "ELOOP",
		Description: "Too many symbolic links.",
		Causes:      []string{"Symlink loop"},
		Remediation: "Fix the broken symlink chain.",
	},
	"ENETUNREACH": {
		Code:        "ENETUNREACH",
		Description: "Network is unreachable.",
		Causes:      []string{"No route to host", "Network down"},
		Remediation: "Check routing and network interfaces.",
	},
	"EHOSTUNREACH": {
		Code:        "EHOSTUNREACH",
		Description: "No route to host.",
		Causes:      []string{"Host unreachable on the network"},
		Remediation: "Check the host, gateway and firewall.",
	},
	"ECONNABORTED": {
		Code:        "ECONNABORTED",
		Description: "Software caused connection abort.",
		Causes:      []string{"Local network issue", "Accept race"},
		Remediation: "Retry; investigate network stability.",
	},
	"ENOBUFS": {
		Code:        "ENOBUFS",
		Description: "No buffer space available.",
		Causes:      []string{"Socket buffers exhausted under load"},
		Remediation: "Tune socket buffers; reduce burst load.",
	},
	"ENODEV": {
		Code:        "ENODEV",
		Description: "No such device.",
		Causes:      []string{"Device not present or unavailable"},
		Remediation: "Check device availability.",
	},
	"EIO": {
		Code:        "EIO",
		Description: "I/O error.",
		Causes:      []string{"Storage failure", "Deferred write-back failed"},
		Remediation: "Investigate storage health; treat as data-loss risk.",
	},
	"EDQUOT": {
		Code:        "EDQUOT",
		Description: "Disk quota exceeded.",
		Causes:      []string{"User/group quota reached"},
		Remediation: "Raise or clear quotas.",
	},
}

// LookupSyscall returns reference data for a syscall, resolving common aliases.
// The second return value is false for unknown syscalls.
func LookupSyscall(name string) (Syscall, bool) {
	name = strings.TrimSpace(strings.ToLower(name))
	if canonical, ok := syscallAliases[name]; ok {
		name = canonical
	}
	s, ok := syscalls[name]
	return s, ok
}

// LookupErrno returns reference data for an errno value such as "ENOENT".
// The code is normalized to uppercase. The second return value is false for
// unknown errnos.
func LookupErrno(code string) (Errno, bool) {
	code = strings.TrimSpace(strings.ToUpper(code))
	e, ok := errnos[code]
	return e, ok
}
