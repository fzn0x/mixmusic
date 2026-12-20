package smb

import (
	"errors"
	"fmt"
	"io/fs"
)

// The errors of a share: its address isn't one, the server refuses the
// user name or the password, has no share or folder of the address's name,
// doesn't answer as an SMB 2 or 3 server, doesn't offer SMB 3.1.1 with
// encryption off the local network, lets the user in as a guest alone,
// lets no guest in, or is off the local network for a guest; a folder
// lists more than a listing reads.
var (
	ErrAddress      = errors.New("smb: not the address of a folder on an SMB server")
	ErrRefused      = errors.New("smb: the server refused the user name or the password")
	ErrNoShare      = fmt.Errorf("smb: the server has no share or folder of this name: %w", fs.ErrNotExist)
	ErrNotSMB       = errors.New("smb: the server doesn't answer as an SMB 2 or 3 server")
	ErrUnencrypted  = errors.New("smb: the server doesn't offer SMB 3.1.1 with encryption, which one off the local network must")
	ErrGuestOnly    = errors.New("smb: the server let in a guest, not the user")
	ErrGuestOff     = errors.New("smb: a guest reads a share on the local network alone")
	ErrGuestRefused = errors.New("smb: the server lets no guest in")
	ErrTooBig       = errors.New("smb: the folder lists more than MixMusic reads")
)

// ConnError is why a share's connection broke, or couldn't be made: a
// net.Error, as the network's failures are.
type ConnError struct{ Err error }

func (e *ConnError) Error() string   { return "smb: the connection broke: " + e.Err.Error() }
func (e *ConnError) Unwrap() error   { return e.Err }
func (e *ConnError) Timeout() bool   { return false }
func (e *ConnError) Temporary() bool { return false }
