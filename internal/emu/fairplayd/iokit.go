package fairplayd

import "context"

const fairPlayIOKitMessageSize = 0x228

// IOKitBridge evaluates the three FairPlayIOKit user-client methods used by fairplayd.
type IOKitBridge interface {
	Call(ctx context.Context, selector uint32, input []byte, outputCapacity uint64) (status uint32, output []byte, err error)
}
