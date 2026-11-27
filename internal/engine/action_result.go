package engine

// Screeps return/error codes.
const (
	OK                     = 0
	ErrNotOwner            = -1
	ErrNoPath              = -2
	ErrNameExists          = -3
	ErrBusy                = -4
	ErrNotFound            = -5
	ErrNotEnoughEnergy     = -6
	ErrNotEnoughResources  = -6
	ErrNotEnoughExtensions = -6
	ErrInvalidTarget       = -7
	ErrFull                = -8
	ErrNotInRange          = -9
	ErrInvalidArgs         = -10
	ErrTired               = -11
	ErrNoBodyPart          = -12
	ErrRCLNotEnough        = -14
	ErrGCLNotEnough        = -15
)
