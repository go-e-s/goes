//go:build unix

package ls

import (
	"fmt"
	"os"
	"os/user"
	"syscall"
)

var nameCache struct{ user, group map[uint]string }

type Stat_t = syscall.Stat_t

func (pi *PathInfo) sys() *Stat_t { return pi.Sys().(*Stat_t) }

func (pi *PathInfo) HasSetgid() bool {
	return (pi.Mode() & os.ModeSetgid) != 0
}

func (pi *PathInfo) HasSetuid() bool {
	return (pi.Mode() & os.ModeSetuid) != 0
}

func (pi *PathInfo) IsBlockDevice() bool {
	return (pi.Mode().Type() & os.ModeDevice) != 0
}

func (pi *PathInfo) IsCharDevice() bool {
	return (pi.Mode().Type() & os.ModeCharDevice) != 0
}

func (pi *PathInfo) IsExecutable() bool {
	m := pi.Mode()
	return m.IsRegular() && m.Perm()&0111 != 0
}

func (pi *PathInfo) IsNamedPipe() bool {
	return (pi.Mode().Type() & os.ModeNamedPipe) != 0
}

func (pi *PathInfo) IsSocket() bool {
	return (pi.Mode().Type() & os.ModeSocket) != 0
}

func (pi *PathInfo) IsSticky() bool {
	return (pi.Mode() & os.ModeSticky) != 0
}

func (pi *PathInfo) IsSymLink() bool {
	return pi.Mode()&os.ModeSymlink != 0
}

func (pi *PathInfo) Major() uint { return uint(pi.sys().Rdev) / 256 }
func (pi *PathInfo) Minor() uint { return uint(pi.sys().Rdev) % 256 }

func (pi *PathInfo) NHardLinks() uint { return uint(pi.sys().Nlink) }

func (pi *PathInfo) NoWriteOther() bool {
	return (pi.Mode().Perm() & syscall.S_IWOTH) == 0
}

func (pi *PathInfo) Uid() uint { return uint(pi.sys().Uid) }
func (pi *PathInfo) Gid() uint { return uint(pi.sys().Gid) }

func (pi *PathInfo) UserName() string {
	uid := pi.Uid()
	if nameCache.user == nil {
		nameCache.user = make(map[uint]string)
	}
	s, ok := nameCache.user[uid]
	if !ok {
		s = fmt.Sprint(uid)
		if u, err := user.LookupId(s); err == nil {
			s = u.Username
		}
		nameCache.user[uid] = s
	}
	return s
}

func (pi *PathInfo) GroupName() string {
	gid := pi.Gid()
	if nameCache.group == nil {
		nameCache.group = make(map[uint]string)
	}
	s, ok := nameCache.group[gid]
	if !ok {
		s = fmt.Sprint(gid)
		if g, err := user.LookupGroupId(s); err == nil {
			s = g.Name
		}
		nameCache.group[gid] = s
	}
	return s
}
